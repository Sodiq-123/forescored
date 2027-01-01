package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/auth"
	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/research"
	"github.com/sodiq/financial-market/backend/internal/say"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/token"
)

// handleResearchOverview lists researched subjects with the latest report
// and how the price has moved since.
func handleResearchOverview(log *slog.Logger, cfg Config, st *store.Store, eng *engine.Engine, tokens *token.Service, rs *research.Service) http.Handler {
	type row struct {
		store.ResearchSubject
		PriceNow float64 `json:"priceNow,omitempty"`
		PriceAt  string  `json:"priceAt,omitempty"`
	}
	const priced = 20 // older subjects: no price lookup
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		subs, err := st.ResearchSubjects(r.Context())
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		rows := make([]row, len(subs))
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
		defer cancel()
		var wg sync.WaitGroup
		for i, x := range subs {
			rows[i].ResearchSubject = x
			if i < priced {
				wg.Go(func() { rows[i].PriceNow, rows[i].PriceAt = researchPrice(ctx, eng, tokens, rs, x.Subject) })
			}
		}
		wg.Wait()
		out := map[string]any{"enabled": rs != nil, "subjects": rows}
		if err := addResearchBudget(r.Context(), out, cfg, st, rs, user(r)); err != nil {
			serverError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, out)
	})
}

// addResearchBudget adds what research costs and how much is left, for the
// server and for this person.
func addResearchBudget(ctx context.Context, out map[string]any, cfg Config, st *store.Store, rs *research.Service, u *auth.User) error {
	if rs == nil {
		return nil
	}
	used, limit, err := allowance(ctx, cfg, st, u, researchReport)
	if err != nil {
		return err
	}
	out["spent"], out["budget"], out["model"], out["estimate"] = rs.MonthSpend(ctx), rs.Budget, rs.Model(), research.EstimateUSD
	out["allowance"] = map[string]int{"used": used, "limit": limit}
	return nil
}

// researchPrice is a researched subject's latest price and its date
// (YYYY-MM-DD), or zero when it can't be found.
func researchPrice(ctx context.Context, eng *engine.Engine, tokens *token.Service, rs *research.Service, subject string) (float64, string) {
	today := time.Now().UTC().Format(time.DateOnly)
	switch {
	case research.IsCoinID(subject):
		if rs != nil {
			if p, err := rs.CoinPrice(ctx, strings.TrimPrefix(subject, "cg:")); err == nil && p > 0 {
				return p, today
			}
		}
	case token.LooksLikeAddress(subject):
		if q, err := tokens.Quote(ctx, subject); err == nil && q.PriceUSD > 0 {
			return q.PriceUSD, today
		}
	default:
		// Series tops up a stale cache, so this is the latest close.
		if ser, err := eng.Market.Series(ctx, subject, false); err == nil && len(ser.Bars) > 0 {
			b := ser.Bars[len(ser.Bars)-1]
			return b.Close, b.Date
		}
	}
	return 0, ""
}

func handleResearchSubject(log *slog.Logger, cfg Config, st *store.Store, eng *engine.Engine, tokens *token.Service, rs *research.Service) http.Handler {
	type historyItem struct {
		ID           int64   `json:"id"`
		CreatedAt    string  `json:"createdAt"`
		Fundamentals string  `json:"fundamentals"`
		Price        float64 `json:"price"`
		CostUSD      float64 `json:"costUsd"`
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		subject := researchKey(r.PathValue("subject"))
		hist, err := st.ResearchHistory(r.Context(), subject, 50)
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		items := []historyItem{}
		for _, h := range hist {
			items = append(items, historyItem{h.ID, h.CreatedAt.UTC().Format(time.RFC3339), h.Fundamentals, h.Price, h.Cost.USD})
		}
		out := map[string]any{"subject": subject, "enabled": rs != nil, "history": items}
		if len(hist) > 0 {
			out["latest"], out["identity"] = hist[0], hist[0].IdentityWarning()
		}
		if rs != nil {
			out["job"] = rs.Job(subject)
		}
		if err := addResearchBudget(r.Context(), out, cfg, st, rs, user(r)); err != nil {
			serverError(log, w, r, err)
			return
		}
		// Today's price, to show how it has moved since each report.
		if p, at := researchPrice(r.Context(), eng, tokens, rs, subject); p > 0 {
			out["priceNow"], out["priceAt"] = p, at
		}
		respond(log, w, r, http.StatusOK, out)
	})
}

func handleResearchReport(log *slog.Logger, st *store.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(log, w, r)
		if !ok {
			return
		}
		rep, err := st.ResearchReport(r.Context(), id)
		if err != nil {
			storeError(log, w, r, err)
			return
		}
		respond(log, w, r, http.StatusOK, rep)
	})
}

// handleResearchStart begins a report, which costs real money. Each member
// has a monthly allowance; the server-wide monthly budget applies to
// everyone. Checking, starting and counting happen one request at a time, so
// two quick clicks can't both use the last one.
func handleResearchStart(log *slog.Logger, cfg Config, st *store.Store, rs *research.Service) http.Handler {
	var mu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rs == nil {
			respondError(log, w, r, http.StatusServiceUnavailable, "Research is switched off on this server.")
			return
		}
		mu.Lock()
		defer mu.Unlock()
		used, limit, err := allowance(r.Context(), cfg, st, user(r), researchReport)
		if err != nil {
			serverError(log, w, r, err)
			return
		}
		if limit >= 0 && used >= limit {
			respondError(log, w, r, http.StatusTooManyRequests, fmt.Sprintf("You've used your %d research report%s for this month. Reports already made are free to read; ask an admin if you need more.", limit, plural(limit)))
			return
		}
		job, err := rs.Start(r.Context(), researchKey(r.PathValue("subject")))
		if err != nil {
			log.Warn("research not started", "err", err)
			respondError(log, w, r, http.StatusUnprocessableEntity, say.Words(err, "We couldn't start this research. Try again in a few minutes."))
			return
		}
		if !user(r).Admin() {
			// The report has started, so count it even if the client has gone.
			if err := st.CountAction(context.WithoutCancel(r.Context()), uid(r), researchReport); err != nil {
				log.Error("count research report", "user", uid(r), "err", err)
			}
		}
		respond(log, w, r, http.StatusAccepted, job)
	})
}

func researchKey(s string) string {
	s = strings.TrimSpace(s)
	if research.IsCoinID(s) {
		return strings.ToLower(s)
	}
	if token.LooksLikeAddress(s) {
		return s
	}
	return strings.ToUpper(s)
}
