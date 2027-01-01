package engine

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/features"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/pooled"
	"github.com/sodiq/financial-market/backend/internal/vol"
)

// Only where ranges held too seldom with a warning on does one widen them.
func TestWhichWarningsWidenTheRange(t *testing.T) {
	for _, c := range []struct {
		key    string
		class  market.AssetClass
		bigger bool
		want   bool
	}{
		{"1d", market.ClassEquity, true, true}, {"1d", market.ClassETF, true, true},
		{"1d", market.ClassEquity, false, false}, {"1w", market.ClassEquity, true, false},
		{"1d", market.ClassCrypto, true, false}, {"1d", market.ClassFuture, true, false},
	} {
		if got := warnWidens(&HorizonForecast{Key: c.key, Size: &SizeView{Bigger: c.bigger}}, c.class); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
	if warnWidens(&HorizonForecast{Key: "1d"}, market.ClassEquity) {
		t.Error("no size forecast, so no warning")
	}
}

// The range shown, the one saved and scored, and the poor case are one range.
func TestAWarningWidensEverythingReadOffTheRange(t *testing.T) {
	r := &vol.Range{Record: vol.Record{N: 900, Separate: 900, From: "2015-01-01", Held: 0.8, HeldLow: 0.78, HeldHigh: 0.82, Below: 0.1},
		Quantiles: map[string]float64{"p10": -0.02, "p50": 0, "p90": 0.02}, Widened: 1, Warned: 1, Sigma: 0.016}
	calm := HorizonForecast{Key: "1d", Bars: 1}
	applyRange(&calm, 100, r)
	r.Warn(0.45)
	hf := HorizonForecast{Key: "1d", Bars: 1}
	applyRange(&hf, 100, r)
	low := -0.02 * vol.WarnStretch(0.45)
	if got := hf.ReturnRange["p10"]; math.Abs(got-math.Expm1(low)) > 1e-12 || got >= calm.ReturnRange["p10"] {
		t.Errorf("the range saved and scored: %v, was %v", got, calm.ReturnRange["p10"])
	}
	if got := hf.PriceTargets["p10"]; math.Abs(got-100*math.Exp(low)) > 1e-9 {
		t.Errorf("the edge shown: %v", got)
	}
	if got := riskPlan(100, &hf, r).StopLoss; got != hf.PriceTargets["p10"] {
		t.Errorf("the poor case is %v", got)
	}
}

// A company that reports before the market opens moves on the day itself, which
// is the next day's range even when the calendar doesn't give the time.
func TestANextReportWithoutATime(t *testing.T) {
	dates, closes := []string{}, []float64{}
	price, last := 100.0, ""
	var evs []earnings.Event
	for d := "2024-01-02"; d < "2026-06-30"; d = addDays(d, 1) {
		if market.US.Between(addDays(d, -1), d) == 0 {
			continue // closed
		}
		if len(dates)%63 == 40 {
			price *= 1.08
			evs = append(evs, earnings.Event{Date: d, Time: "unknown", EPS: 1, Forecast: 1, SurprisePct: 0})
		}
		dates, closes, last = append(dates, d), append(closes, price), d
	}
	next := addDays(last, 1)
	for market.US.Between(last, next) == 0 {
		next = addDays(next, 1)
	}
	p := &prepared{covered: true, class: market.ClassEquity, asOf: last, mat: &features.Matrix{Dates: dates, Close: closes},
		events: append(evs, earnings.Event{Date: next, Time: "unknown", EPS: math.NaN(), Forecast: math.NaN(), SurprisePct: math.NaN()})}
	info := buildEarnings(p, "2010-01-01")
	if info.Next == nil || info.Next.BarsAway != 1 {
		t.Fatal(fmt.Sprintf("the next report is inside the next day: %+v", info.Next))
	}
	if r := info.reacts[len(info.reacts)-1]; r.After-r.Before != 1 || math.Abs(closes[r.After]/closes[r.Before]-1.08) > 1e-9 {
		t.Errorf("its last reaction was the day of the report: %+v", r)
	}
}

func TestWarningNeedsItsOwnRecord(t *testing.T) {
	band := func(follows float64, outside bool) *pooled.WarnBand {
		return &pooled.WarnBand{N: 500, Follows: follows, Outside: outside}
	}
	for _, c := range []struct {
		like *pooled.WarnBand
		says string
	}{
		{band(0.32, false), ""},
		{band(0.296, true), ""}, // shown as 30%
		{band(0.276, true), "on other large US shares, one followed only 28% of the time"},
		{nil, "haven't tested enough warnings"},
	} {
		if got := doubt(c.like); (got == "") != (c.says == "") || !strings.Contains(got, c.says) {
			t.Errorf("%+v: %q", c.like, got)
		}
	}
	if !warnWidens(&HorizonForecast{Key: "1d", Size: &SizeView{Doubted: true}}, market.ClassEquity) {
		t.Error("the range forgets the signs of a big move when no warning is given")
	}
}
