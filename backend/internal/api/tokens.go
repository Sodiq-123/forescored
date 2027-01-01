package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/token"
)

// tokenReportAge is how long a safety report is reused unless refresh=1.
const tokenReportAge = 10 * time.Minute

// handleToken returns the safety report for a Solana, Ethereum or Base token.
func handleToken(log *slog.Logger, st *store.Store, tokens *token.Service, lim *limits) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addr := r.PathValue("address")
		if !token.LooksLikeAddress(addr) {
			respondError(log, w, r, http.StatusNotFound, "That isn't a coin's address on Solana, Ethereum or Base.")
			return
		}
		if r.URL.Query().Get("refresh") != "1" {
			rep, err := st.LatestTokenReport(r.Context(), addr, tokenReportAge)
			if err == nil {
				respond(log, w, r, http.StatusOK, rep)
				return
			}
			if !errors.Is(err, store.ErrNotFound) {
				log.Warn("saved token report", "err", err)
			}
		}
		if !allowHeavy(log, w, r, lim) {
			return
		}
		rep, err := tokens.Report(r.Context(), addr)
		if err != nil {
			lookupError(log, w, r, http.StatusBadGateway, err, "this coin")
			return
		}
		if rep.ContractUnchecked {
			prev, err := st.LatestTokenReport(r.Context(), addr, 365*24*time.Hour)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				log.Warn("earlier token report", "err", err)
			}
			if err == nil {
				rep.Remember(prev)
			}
		}
		if err := st.SaveTokenReport(r.Context(), rep); err != nil {
			log.Warn("save token report", "err", err)
		}
		respond(log, w, r, http.StatusOK, rep)
	})
}

// handleTokenRanks returns a token's place in the meme-coin ranking, if it
// is one of the ranked coins.
func handleTokenRanks(log *slog.Logger, tokens *token.Service, models *pooled.Trainer) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out := []pooled.SymbolRank{}
		if tokens.Registry != nil {
			if l, err := tokens.Registry.ByAddressNoRank(r.Context(), r.PathValue("address")); err == nil && l != nil {
				if m, ok := market.MemeByID(l.ID); ok {
					for _, rk := range models.RanksFor(m.Ticker) {
						if rk.Universe == "meme" {
							out = append(out, rk)
						}
					}
				}
			}
		}
		respond(log, w, r, http.StatusOK, out)
	})
}

// handleTokenSearch and handleCoinSearch feed the search box as someone
// types, so a failed lookup is an empty list rather than an error.
func handleTokenSearch(log *slog.Logger, tokens *token.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if len(q) < 2 || token.LooksLikeAddress(q) {
			respond(log, w, r, http.StatusOK, []any{})
			return
		}
		res, err := tokens.Search(r.Context(), q)
		if err != nil {
			log.Warn("token search", "err", err)
			respond(log, w, r, http.StatusOK, []any{})
			return
		}
		respond(log, w, r, http.StatusOK, res)
	})
}

// handleCoinSearch finds coins on CoinGecko on any blockchain (for research).
func handleCoinSearch(log *slog.Logger, tokens *token.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if len(q) < 2 || tokens.Registry == nil || token.LooksLikeAddress(q) {
			respond(log, w, r, http.StatusOK, []any{})
			return
		}
		res, err := tokens.Registry.Coins(r.Context(), q)
		if err != nil {
			log.Warn("coin search", "err", err)
			respond(log, w, r, http.StatusOK, []any{})
			return
		}
		respond(log, w, r, http.StatusOK, res[:min(5, len(res))])
	})
}
