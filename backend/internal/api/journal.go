package api

import (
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
	Entry    float64  `json:"entry"`  // defaults to the current price
	Stop     *float64 `json:"stop"`
	Target   *float64 `json:"target"`
	OpenedAt string   `json:"openedAt"` // defaults to today
	Signal   string   `json:"signal"`
	Note     string   `json:"note"`
}

func (q openRequest) Valid(context.Context) map[string]string {
	problems := map[string]string{}
	if strings.TrimSpace(q.Symbol) == "" {
		problems["symbol"] = "symbol required"
	}
	if q.Quantity <= 0 && q.Amount <= 0 {
		problems["quantity"] = "need a positive quantity or amount"
	}
	if q.OpenedAt != "" && !isDate(q.OpenedAt) {
		problems["openedAt"] = "the date must be YYYY-MM-DD"
	}
	return problems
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
				respondError(log, w, r, http.StatusUnprocessableEntity, err.Error())
				return
			}
			p.Kind, p.Chain, p.Name, price = "token", q.Chain, q.Symbol, q.PriceUSD
		} else {
			p.Symbol = strings.ToUpper(p.Symbol)
			var err error
			if price, _, err = jr.Price(r.Context(), p.Kind, p.Symbol); err != nil {
				respondError(log, w, r, http.StatusUnprocessableEntity, err.Error())
				return
			}
		}
		p.Entry = req.Entry
		if p.Entry <= 0 {
			p.Entry = price
		}
		if p.Entry <= 0 {
			respondError(log, w, r, http.StatusUnprocessableEntity, "no current price; enter the price you paid")
			return
		}
		if p.Stop != nil && *p.Stop >= p.Entry {
			respondError(log, w, r, http.StatusBadRequest, "the stop must be below the entry price (the journal records long positions)")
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
		Exit float64 `json:"exit"`
		Date string  `json:"date"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		req, err := decodeOptional[request](r)
		if err != nil || (req.Date != "" && !isDate(req.Date)) {
			respondError(log, w, r, http.StatusBadRequest, "invalid request")
			return
		}
		if req.Exit <= 0 {
			p, err := openPosition(r.Context(), st, uid(r), id)
			if err != nil {
				storeError(log, w, r, err)
				return
			}
			if req.Exit, _, err = jr.Price(r.Context(), p.Kind, p.Symbol); err != nil {
				respondError(log, w, r, http.StatusUnprocessableEntity, "no current price; enter the exit price: "+err.Error())
				return
			}
		}
		if req.Date == "" {
			req.Date = time.Now().Format(time.DateOnly)
		}
		if err := st.ClosePosition(r.Context(), uid(r), id, req.Date, req.Exit); err != nil {
			storeError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, map[string]any{"ok": true, "exit": req.Exit})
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
			respondError(log, w, r, http.StatusUnprocessableEntity, err.Error())
			return
		}
		respond(log, w, r, http.StatusOK, map[string]any{"symbol": sym, "kind": kind, "price": p})
	})
}
