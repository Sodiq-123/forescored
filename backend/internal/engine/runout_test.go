package engine

import (
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/market"
)

func TestSettle(t *testing.T) {
	report := func(symbol, class, asOf string) *Report {
		r := &Report{Symbol: symbol, Class: class, AsOf: asOf}
		for _, h := range market.HorizonsFor(market.AssetClass(class)) {
			r.Horizons = append(r.Horizons, HorizonForecast{Key: h.Key, Bars: h.Bars, Available: true, TargetDate: "2026-12-30"})
		}
		return r
	}
	at := func(s string) time.Time {
		x, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	for _, c := range []struct {
		name, symbol, class, asOf, now string
		marked                         map[string]string
		target                         string // of the day-ahead forecast
		out                            string // which horizons have run out
	}{
		{"its day is still trading", "AAPL", "equity", "2026-12-29", "2026-12-30T20:59:00Z", nil, "2026-12-30", ""},
		{"its day has closed", "AAPL", "equity", "2026-12-29", "2026-12-30T21:00:00Z", nil, "2026-12-30", "1d"},
		{"a holiday isn't its day", "AAPL", "equity", "2026-12-31", "2027-01-03T12:00:00Z", nil, "2027-01-04", ""},
		{"marked, whatever the clock says", "AAPL", "equity", "2026-12-29", "2026-12-30T20:00:00Z", map[string]string{"1d": "2026-12-29"}, "2026-12-30", "1d"},
		{"an earlier one was marked", "AAPL", "equity", "2026-12-30", "2026-12-31T12:00:00Z", map[string]string{"1d": "2026-12-29"}, "2026-12-31", ""},
		{"two weeks old", "AAPL", "equity", "2026-12-14", "2026-12-28T22:00:00Z", nil, "2026-12-15", "1d 1w"},
		{"a coin's day ends at midnight UTC", "BTC-USD", "crypto", "2026-12-30", "2026-12-31T23:59:00Z", nil, "2026-12-31", ""},
		{"and has ended", "BTC-USD", "crypto", "2026-12-30", "2027-01-01T00:00:00Z", nil, "2026-12-31", "1d"},
	} {
		r := report(c.symbol, c.class, c.asOf)
		r.Settle(at(c.now), c.marked)
		out := ""
		for _, h := range r.Horizons {
			if h.RunOut {
				out += " " + h.Key
			}
		}
		if len(out) > 0 {
			out = out[1:]
		}
		if out != c.out || r.Horizons[0].TargetDate != c.target {
			t.Errorf("%s: run out %q for %s, want %q for %s", c.name, out, r.Horizons[0].TargetDate, c.out, c.target)
		}
	}
}
