package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/say"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/strategies"
	"github.com/sodiq/financial-market/backend/internal/token"
)

// What a stored result needs before a person sees it: which of its forecasts have
// run out since, and no text meant for the server's log.

// present does that for reports. Every route that shows one calls it.
func present(ctx context.Context, st *store.Store, now time.Time, reps ...*engine.Report) error {
	syms := make([]string, len(reps))
	for i, r := range reps {
		syms[i] = r.Symbol
	}
	marked, err := st.MarkedTo(ctx, syms)
	if err != nil {
		return err
	}
	for _, r := range reps {
		r.Settle(now, marked[r.Symbol])
		r.CleanNotes()
	}
	return nil
}

// presentScan does it for a scan.
func presentScan(s *engine.ScanResult, now time.Time) {
	for _, list := range [][]engine.ScanItem{s.Buys, s.Avoid, s.NoEdge, s.Failed} {
		for i := range list {
			it := &list[i]
			it.Error = ""
			class := market.AssetClass(it.Class)
			asOf := cmp.Or(it.AsOf, market.VenueOf(it.Symbol, class).LastOpen(s.StartedAt)) // older scans didn't save the day
			for _, h := range market.HorizonsFor(class) {
				if h.Key == s.Horizon {
					var ends time.Time
					ends, it.RunOut = engine.RunOut(it.Symbol, class, asOf, h.Bars, now)
					it.AsOf, it.EndsAt = asOf, &ends
				}
			}
		}
	}
}

// rankingView is a ranking with when the stretch it ranks is over.
type rankingView struct {
	*pooled.RankModel
	EndsAt time.Time `json:"endsAt"`
	RunOut bool      `json:"runOut"`
}

func presentRankings(ms []*pooled.RankModel, now time.Time) []rankingView {
	out := make([]rankingView, len(ms))
	for i, m := range ms {
		class := market.ClassEquity
		if m.Universe == "crypto" || m.Universe == "meme" {
			class = market.ClassCrypto
		}
		out[i].RankModel = m
		out[i].EndsAt, out[i].RunOut = engine.RunOut("", class, m.AsOf, m.Bars, now)
	}
	return out
}

// words is what a failed lookup of a symbol tells the person.
func words(err error, symbol string) string {
	switch {
	case errors.Is(err, market.ErrUnknownSymbol):
		return fmt.Sprintf("We don't know the symbol %s. Check the spelling, or search by name.", symbol)
	case errors.Is(err, token.ErrNotFound):
		return "We couldn't find that coin on Solana, Ethereum or Base."
	}
	return say.Words(err, fmt.Sprintf("We can't get prices for %s right now. Try again in a few minutes.", symbol))
}

// lookupError replies in one plain sentence and keeps the details for the log.
func lookupError(log *slog.Logger, w http.ResponseWriter, r *http.Request, status int, err error, symbol string) {
	if errors.Is(err, market.ErrUnknownSymbol) || errors.Is(err, token.ErrNotFound) {
		status = http.StatusNotFound
	}
	if r.Context().Err() == nil {
		log.Warn("lookup failed", "path", r.URL.Path, "symbol", symbol, "err", err)
	}
	respondError(log, w, r, status, words(err, symbol))
}

// jobFailed replaces a background job's error, which the job has logged.
func jobFailed(err *string, what string) {
	if *err != "" {
		*err = what + " didn't finish. The server's log says why."
	}
}

func trainingProgress(models *pooled.Trainer) pooled.Progress {
	p := models.Progress()
	jobFailed(&p.LastError, "The last training")
	return p
}

func earningsProgress(earn *earnings.Service) earnings.Progress {
	p := earn.Progress()
	jobFailed(&p.LastError, "The earnings download")
	return p
}

func testsProgress(strat *strategies.Service) strategies.Progress {
	p := strat.Progress()
	jobFailed(&p.LastError, "The last run")
	return p
}
