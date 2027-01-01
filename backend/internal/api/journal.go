package api

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/sodiq/financial-market/backend/internal/journal"
	"github.com/sodiq/financial-market/backend/internal/learn"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/token"
)

func handleJournal(log *slog.Logger, jr *journal.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sum, err := jr.Summary(r.Context(), uid(r))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, sum)
	})
}

type openRequest struct {
	Symbol   string   `json:"symbol"`
	Quantity float64  `json:"quantity"`
	Amount   float64  `json:"amount"` // money to invest, if quantity is not given
	Entry    *float64 `json:"entry"`  // defaults to the current price
	Stop     *float64 `json:"stop"`
	Target   *float64 `json:"target"`
	OpenedAt string   `json:"openedAt"` // defaults to today
	Signal   string   `json:"signal"`
	Note     string   `json:"note"`
}

func (q openRequest) Valid(context.Context) map[string]string {
	problems := map[string]string{}
	if strings.TrimSpace(q.Symbol) == "" {
		problems["symbol"] = "Say what you're buying: a symbol, or a coin's address."
	}
	if q.Quantity < 0 || q.Amount < 0 || q.Quantity == 0 && q.Amount == 0 {
		problems["quantity"] = "Say how much to buy, as an amount above zero."
	}
	for field, price := range map[string]*float64{"entry": q.Entry, "stop": q.Stop, "target": q.Target} {
		if price != nil && *price <= 0 {
			problems[field] = map[string]string{
				"entry": "The price you bought at has to be above zero.", "stop": "The stop has to be above zero.", "target": "The target has to be above zero.",
			}[field]
		}
	}
	if q.OpenedAt != "" {
		if msg := tradeDay(q.OpenedAt, time.Now()); msg != "" {
			problems["openedAt"] = msg
		} else if q.Entry == nil && dayOver(q.OpenedAt, time.Now()) {
			problems["entry"] = "Type the price you bought at that day. We only fill in today's."
		}
	}
	return problems
}

// tradeDay says what's wrong with the day of a trade, or "". A day counts as
// today as soon as it has begun anywhere: the person may be ahead of the server.
func tradeDay(date string, now time.Time) string {
	switch {
	case !isDate(date):
		return "Write the day like 2026-03-31."
	case date > now.UTC().Add(14*time.Hour).Format(time.DateOnly):
		return "That day hasn't come yet."
	}
	return ""
}

// dayOver reports whether a day is over everywhere, so today's price is not its price.
func dayOver(date string, now time.Time) bool {
	return date < now.UTC().Add(-12*time.Hour).Format(time.DateOnly)
}

// levelsProblem says when a stop or a target is on the wrong side of the price paid.
func levelsProblem(entry float64, stop, target *float64) string {
	switch {
	case stop != nil && *stop >= entry:
		return "The stop has to be below the price you buy at."
	case target != nil && *target <= entry:
		return "The target has to be above the price you buy at."
	}
	return ""
}

// handleJournalOpen records a paper trade at the given or the current price.
func handleJournalOpen(log *slog.Logger, st *store.Store, tokens *token.Service, jr *journal.Service, lrn *learn.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := validBody[openRequest](log, w, r)
		if !ok {
			return
		}
		p := store.Position{
			Symbol: strings.TrimSpace(req.Symbol), Kind: "asset", Stop: req.Stop, Target: req.Target,
			Signal: req.Signal, Note: req.Note, OpenedAt: req.OpenedAt, Quantity: req.Quantity,
		}
		var price float64
		if token.LooksLikeAddress(p.Symbol) {
			q, err := tokens.Quote(r.Context(), p.Symbol)
			if err != nil {
				lookupError(log, w, r, http.StatusUnprocessableEntity, err, "this coin")
				return
			}
			p.Kind, p.Chain, p.Name, price = "token", q.Chain, q.Symbol, q.PriceUSD
		} else {
			p.Symbol = strings.ToUpper(p.Symbol)
			var err error
			if price, _, err = jr.Price(r.Context(), p.Kind, p.Symbol); err != nil {
				lookupError(log, w, r, http.StatusUnprocessableEntity, err, p.Symbol)
				return
			}
		}
		p.Entry = price
		if req.Entry != nil {
			p.Entry = *req.Entry
		}
		if p.Entry <= 0 {
			respondError(log, w, r, http.StatusUnprocessableEntity, "We have no price for this today. Type the price you bought at.")
			return
		}
		if msg := levelsProblem(p.Entry, p.Stop, p.Target); msg != "" {
			respondError(log, w, r, http.StatusBadRequest, msg)
			return
		}
		// The buy fee comes out of the amount, as at a real broker: $1,000 at a
		// 0.1% fee buys $999 of the asset.
		settings, err := jr.Settings(r.Context(), uid(r))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		p.FeeRate = settings.FeeRate(p.Kind, p.Symbol)
		if p.Quantity <= 0 {
			p.Quantity = req.Amount / (p.Entry * (1 + p.FeeRate))
		}
		p.FeeOpen = p.Quantity * p.Entry * p.FeeRate
		if p.OpenedAt == "" {
			p.OpenedAt = time.Now().Format(time.DateOnly)
		}
		p.Edge = lrn.Edge(r.Context(), p.Kind, p.Symbol, p.Signal, p.OpenedAt)
		if err := st.AddPosition(r.Context(), uid(r), &p); err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, p)
	})
}

// handleJournalClose closes a position at the given or the current price.
func handleJournalClose(log *slog.Logger, st *store.Store, jr *journal.Service) http.Handler {
	type request struct {
		Exit *float64 `json:"exit"` // defaults to the current price
		Date string   `json:"date"` // defaults to today
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		req, err := decodeOptional[request](r)
		if err != nil {
			respondError(log, w, r, http.StatusBadRequest, "invalid request")
			return
		}
		p, err := openPosition(r.Context(), st, uid(r), id)
		if err != nil {
			storeError(log, w, r, err)
			return
		}
		now := time.Now()
		msg := ""
		switch {
		case req.Exit != nil && *req.Exit <= 0:
			msg = "The price you sold at has to be above zero."
		case req.Date != "":
			if msg = tradeDay(req.Date, now); msg == "" && req.Date < p.OpenedAt {
				msg = "You can't sell before the day you bought."
			} else if msg == "" && req.Exit == nil && dayOver(req.Date, now) {
				msg = "Type the price you sold at that day. We only fill in today's."
			}
		}
		if msg != "" {
			respondError(log, w, r, http.StatusBadRequest, msg)
			return
		}
		var exit float64
		if req.Exit != nil {
			exit = *req.Exit
		} else if exit, _, err = jr.Price(r.Context(), p.Kind, p.Symbol); err != nil {
			lookupError(log, w, r, http.StatusUnprocessableEntity, err, cmp.Or(p.Name, p.Symbol))
			return
		}
		if req.Date == "" {
			req.Date = max(now.Format(time.DateOnly), p.OpenedAt) // it may have been opened a time zone ahead
		}
		if err := st.ClosePosition(r.Context(), uid(r), id, req.Date, exit); err != nil {
			storeError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, map[string]any{"ok": true, "exit": exit})
	})
}

// openPosition finds one of the person's open positions.
func openPosition(ctx context.Context, st *store.Store, uid, id int64) (store.Position, error) {
	ps, err := st.Positions(ctx, uid)
	if err != nil {
		return store.Position{}, err
	}
	for _, p := range ps {
		if p.ID == id && p.ClosedAt == nil {
			return p, nil
		}
	}
	return store.Position{}, store.ErrNotFound
}

func handleJournalDelete(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		if err := st.DeletePosition(r.Context(), uid(r), id); err != nil {
			storeError(log, w, r, err)
			return
		}
		respondOK(log, w, r)
	})
}

func handleJournalSettings(log *slog.Logger, jr *journal.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := body[journal.Settings](log, w, r)
		if !ok {
			return
		}
		err := jr.SaveSettings(r.Context(), uid(r), req)
		if errors.Is(err, journal.ErrInvalid) {
			respondError(log, w, r, http.StatusBadRequest, err.Error())
			return
		}
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, req)
	})
}

// handleQuote returns a current price for a symbol or token address.
func handleQuote(log *slog.Logger, jr *journal.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sym, kind := strings.TrimSpace(r.URL.Query().Get("symbol")), "asset"
		if token.LooksLikeAddress(sym) {
			kind = "token"
		} else {
			sym = strings.ToUpper(sym)
		}
		p, _, err := jr.Price(r.Context(), kind, sym)
		if err != nil {
			lookupError(log, w, r, http.StatusUnprocessableEntity, err, sym)
			return
		}
		respond(log, w, r, http.StatusOK, map[string]any{"symbol": sym, "kind": kind, "price": p})
	})
}
