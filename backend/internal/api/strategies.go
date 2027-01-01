package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strings"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/fundamentals"
	"github.com/sodiq/financial-market/backend/internal/levels"
	"github.com/sodiq/financial-market/backend/internal/strategies"
)

type quarterRow struct {
	fundamentals.Quarter
	Price *float64 // share price on the day the figures were known
	PE    *float64 // price ÷ earnings, with today's share count
}

// MarshalJSON adds price and P/E to the quarter's own JSON (the embedded
// Quarter's MarshalJSON would otherwise be used alone).
func (q quarterRow) MarshalJSON() ([]byte, error) {
	b, err := json.Marshal(q.Quarter)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	m["price"], m["pe"] = q.Price, q.PE
	return json.Marshal(m)
}

func ptr(x float64) *float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return nil
	}
	return &x
}

// handleBusinessVsPrice is the per-stock "Business vs price" panel.
func handleBusinessVsPrice(log *slog.Logger, eng *engine.Engine, fund *fundamentals.Service, strat *strategies.Service) http.Handler {
	const quartersShown = 28
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sym := strings.ToUpper(r.PathValue("symbol"))
		c, err := fund.Get(r.Context(), sym, r.URL.Query().Get("refresh") == "1")
		if errors.Is(err, fundamentals.ErrNoFilings) {
			respondError(log, w, r, http.StatusNotFound, "This company has no filings with the US regulator. Only companies listed in the US do.")
			return
		}
		if err != nil {
			log.Warn("company filings", "symbol", sym, "err", err)
			respondError(log, w, r, http.StatusBadGateway, "We couldn't get this company's figures right now. Try again in a few minutes.")
			return
		}
		ser, err := eng.Market.Series(r.Context(), sym, false)
		if err != nil {
			lookupError(log, w, r, http.StatusBadGateway, err, sym)
			return
		}
		prices := strategies.PricesOf(ser)
		out := map[string]any{"symbol": sym, "name": c.Name, "cik": c.CIK, "fetchedAt": c.FetchedAt, "rules": fundamentals.DefaultRules}
		if cmp := fundamentals.Compare(c, prices, len(prices.Dates)-1, fundamentals.DefaultRules); cmp != nil {
			out["comparison"] = cmp
		}
		shares := latestShares(c)
		rows := []quarterRow{}
		for _, q := range c.Quarters[max(0, len(c.Quarters)-quartersShown):] {
			row := quarterRow{Quarter: q}
			if q.Known != "" {
				if p, i := prices.At(q.Known); i >= 0 {
					row.Price = ptr(p)
					if q.NetIncome > 0 && shares > 0 {
						row.PE = ptr(p * shares / q.NetIncome)
					}
				}
			}
			rows = append(rows, row)
		}
		out["quarters"] = rows
		if res := strat.Results(r.Context()); res != nil && res.Value != nil {
			v := res.Value
			out["backtest"] = map[string]any{"status": v.Status, "note": v.StatusNote, "portfolio": v.Portfolio, "groups": v.Groups, "from": v.From, "to": v.To, "at": res.At}
		}
		respond(log, w, r, http.StatusOK, out)
	})
}

// latestShares is the most recent share count filed, or NaN.
func latestShares(c *fundamentals.Company) float64 {
	for _, q := range slices.Backward(c.Quarters) {
		if q.Shares > 0 { // false for NaN
			return q.Shares
		}
	}
	return math.NaN()
}

// handleChartLevels is the per-stock "Chart levels" panel.
func handleChartLevels(log *slog.Logger, eng *engine.Engine, strat *strategies.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sym := strings.ToUpper(r.PathValue("symbol"))
		ser, err := eng.Market.Series(r.Context(), sym, false)
		if err != nil {
			lookupError(log, w, r, http.StatusBadGateway, err, sym)
			return
		}
		out := map[string]any{"symbol": sym, "view": levels.Analyse(strategies.Weekly(ser)), "breakEven": levels.BreakEven}
		if res := strat.Results(r.Context()); res != nil && res.Levels != nil {
			out["test"], out["testAt"] = res.Levels, res.At
		}
		respond(log, w, r, http.StatusOK, out)
	})
}
