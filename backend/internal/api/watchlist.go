package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/token"
)

func handleWatchlist(log *slog.Logger, st *store.Store) http.Handler {
	type horizon struct {
		Key        string  `json:"key"`
		Signal     string  `json:"signal"`
		PUp        float64 `json:"pUp"`
		Status     string  `json:"status"`
		Conviction int     `json:"conviction"`
		Available  bool    `json:"available"`
	}
	type item struct {
		Symbol      string     `json:"symbol"`
		Name        string     `json:"name,omitempty"`
		Price       float64    `json:"price,omitempty"`
		Change1d    float64    `json:"change1d,omitempty"`
		Currency    string     `json:"currency,omitempty"`
		AsOf        string     `json:"asOf,omitempty"`
		GeneratedAt *time.Time `json:"generatedAt,omitempty"`
		ReportID    int64      `json:"reportId,omitempty"`
		Horizons    []horizon  `json:"horizons"`
		Warnings    int        `json:"warnings"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		syms, err := st.Watchlist(r.Context(), uid(r))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		out := []item{}
		for _, sym := range syms {
			it := item{Symbol: sym, Horizons: []horizon{}}
			rep, err := st.LatestReport(r.Context(), sym)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				serverError(log, w, r, err)
				return
			}
			if err == nil {
				it = item{
					Symbol: sym, Name: rep.Name, Price: rep.Price, Change1d: rep.Change1d, Currency: rep.Currency, AsOf: rep.AsOf,
					GeneratedAt: &rep.GeneratedAt, ReportID: rep.ID, Horizons: []horizon{}, Warnings: len(rep.Warnings),
				}
				for _, h := range rep.Horizons {
					it.Horizons = append(it.Horizons, horizon{h.Key, h.Signal, h.PUp, h.Status, h.Conviction, h.Available})
				}
			}
			out = append(out, it)
		}
		respond(log, w, r, http.StatusOK, out)
	})
}

type watchRequest struct {
	Symbol string `json:"symbol"`
}

func (q watchRequest) Valid(context.Context) map[string]string {
	if strings.TrimSpace(q.Symbol) == "" {
		return map[string]string{"symbol": "symbol required"}
	}
	return nil
}

// handleWatchAdd adds an asset, or a DEX token after confirming it exists
// (tokens are stored under their canonical address).
func handleWatchAdd(log *slog.Logger, st *store.Store, tokens *token.Service) http.Handler {
	added := func(w http.ResponseWriter, r *http.Request, err error, reply map[string]string) {
		if errors.Is(err, store.ErrWatchFull) {
			respondError(log, w, r, http.StatusUnprocessableEntity, err.Error())
			return
		}
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, reply)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, ok := validBody[watchRequest](log, w, r)
		if !ok {
			return
		}
		sym := strings.TrimSpace(req.Symbol)
		if !token.LooksLikeAddress(sym) {
			added(w, r, st.AddWatch(r.Context(), uid(r), sym), map[string]string{"ok": "added", "kind": "asset"})
			return
		}
		q, err := tokens.Quote(r.Context(), sym)
		if err != nil {
			respondError(log, w, r, http.StatusUnprocessableEntity, err.Error())
			return
		}
		added(w, r, st.AddWatchToken(r.Context(), uid(r), q.Address, q.Chain),
			map[string]string{"ok": "added", "kind": "token", "address": q.Address})
	})
}

func handleWatchRemove(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := st.RemoveWatch(r.Context(), uid(r), r.PathValue("symbol")); err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, map[string]string{"ok": "removed"})
	})
}

// tokenBriefs returns a person's watched tokens with their latest check
// (nil for one not checked in the last year).
func tokenBriefs(ctx context.Context, st *store.Store, uid int64) ([]watchedToken, error) {
	ts, err := st.WatchTokens(ctx, uid)
	if err != nil {
		return nil, err
	}
	out := []watchedToken{}
	for _, t := range ts {
		it := watchedToken{Address: t.Address, Chain: t.Chain}
		rep, err := st.LatestTokenReport(ctx, t.Address, 365*24*time.Hour)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		if err == nil {
			b := rep.Brief()
			it.Brief = &b
		}
		out = append(out, it)
	}
	return out, nil
}

type watchedToken struct {
	Address string       `json:"address"`
	Chain   string       `json:"chain"`
	Brief   *token.Brief `json:"brief,omitempty"`
}

func handleWatchTokens(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out, err := tokenBriefs(r.Context(), st, uid(r))
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, out)
	})
}
