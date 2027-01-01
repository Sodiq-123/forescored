package main

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/store"
)

func TestRescore(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dbURL := store.TestDatabaseURL(t)
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	// Next-day forecasts made on 2 January, scored at the price given.
	score := func(symbol string, r float64) {
		t.Helper()
		if err := st.SaveReport(ctx, &engine.Report{OnClose: true, Symbol: symbol, AsOf: "2024-01-02", GeneratedAt: time.Now(),
			Horizons: []engine.HorizonForecast{{Key: "1d", Bars: 1, TargetDate: "2024-01-03", Available: true, PUp: 0.6}}}); err != nil {
			t.Fatal(err)
		}
		due, err := st.DuePredictions(ctx, "2024-01-05")
		if err != nil || len(due) != 1 {
			t.Fatalf("due: %+v %v", due, err)
		}
		if err := st.ResolvePrediction(ctx, due[0].ID, "2024-01-03", r); err != nil {
			t.Fatal(err)
		}
	}
	score("EARLY", 0.04)  // scored during the day, which then closed at 95
	score("RIGHT", -0.05) // scored on the close
	score("GONE", 0.01)   // no stored prices
	score("TODAY", 0.02)  // stored prices end before that day closed
	prices := func(symbol string, fetched time.Time) {
		t.Helper()
		if err := st.PriceCache().Put(symbol, &market.Series{Meta: market.Meta{Symbol: symbol, Provider: "test", Timezone: "America/New_York"}, FetchedAt: fetched,
			Bars: []market.Bar{{Date: "2024-01-02", Close: 100}, {Date: "2024-01-03", Close: 95}}}); err != nil {
			t.Fatal(err)
		}
	}
	prices("EARLY", time.Date(2024, 1, 5, 12, 0, 0, 0, time.UTC))
	prices("RIGHT", time.Date(2024, 1, 5, 12, 0, 0, 0, time.UTC))
	prices("TODAY", time.Date(2024, 1, 3, 17, 0, 0, 0, time.UTC))

	getenv := func(k string) string { return map[string]string{"DATABASE_URL": dbURL, "EARNINGS_FROM": "off"}[k] }
	server := func(args ...string) string {
		t.Helper()
		out := &output{}
		if err := run(ctx, append([]string{"server"}, args...), getenv, out, out); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out.String()
	}
	returns := func() map[string]float64 {
		t.Helper()
		all, err := st.AllResolvedPredictions(ctx)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]float64{}
		for _, p := range all {
			m[p.Symbol] = math.Round(1e6**p.RealizedReturn) / 1e6
		}
		return m
	}

	out := server("-rescore")
	if !strings.Contains(out, "4 scored forecasts: 1 outcomes change (1 of them flip between up and down), 1 stay, 2 left alone") || !strings.Contains(out, "Nothing was saved") {
		t.Errorf("dry run printed:\n%s", out)
	}
	if got := returns(); got["EARLY"] != 0.04 {
		t.Errorf("the dry run changed an outcome: %v", got)
	}
	server("-rescore", "-apply")
	got := returns()
	for symbol, want := range map[string]float64{"EARLY": -0.05, "RIGHT": -0.05, "GONE": 0.01, "TODAY": 0.02} {
		if got[symbol] != want {
			t.Errorf("%s scored %v, want %v", symbol, got[symbol], want)
		}
	}
	if out := server("-rescore"); !strings.Contains(out, " 0 outcomes change") {
		t.Errorf("a second run still finds changes:\n%s", out)
	}
	if err := run(ctx, []string{"server", "-apply"}, getenv, &output{}, &output{}); err == nil {
		t.Error("-apply was accepted without -rescore")
	}
}
