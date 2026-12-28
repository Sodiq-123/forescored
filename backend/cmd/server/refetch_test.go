package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/store"
)

type fixedPrices map[string]*market.Series

func (fixedPrices) Name() string { return "yahoo" }
func (f fixedPrices) Fetch(_ context.Context, symbol string) (*market.Series, error) {
	if s := f[symbol]; s != nil {
		return s, nil
	}
	return nil, market.ErrNotFound
}

func TestRefetchReportsFirstAndAppliesOnRequest(t *testing.T) {
	t.Parallel()
	st := store.OpenTest(t)
	cache := st.PriceCache()
	bars := func(symbol, provider string, n int) *market.Series {
		s := &market.Series{Meta: market.Meta{Symbol: symbol, Provider: provider}, FetchedAt: time.Now()}
		for i := range n {
			c := 100 + float64(i%5)
			day := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i+1-n)
			s.Bars = append(s.Bars, market.Bar{Date: day.Format(time.DateOnly), Open: c, High: c, Low: c, Close: c})
		}
		return s
	}
	for _, s := range []*market.Series{bars("GOOD", "yahoo", 400), bars("FELLBACK", "nasdaq", 400), bars("GONE", "yahoo", 1)} {
		if err := cache.Put(s.Meta.Symbol, s); err != nil {
			t.Fatal(err)
		}
	}
	mkt := market.NewServiceWithProviders(cache, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)),
		fixedPrices{"FELLBACK": bars("FELLBACK", "yahoo", 400)})
	provider := func(sym string) string {
		s, _ := cache.Get(sym, 0)
		return s.Meta.Provider
	}

	var out bytes.Buffer
	if err := refetchPrices(t.Context(), &out, cache, mkt, false); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); strings.Contains(got, "GOOD") || !strings.Contains(got, "3 series checked, 2 listed (1 of them stubs), 0 replaced") {
		t.Errorf("report:\n%s", got)
	}
	if provider("FELLBACK") != "nasdaq" {
		t.Error("changed without -apply")
	}

	out.Reset()
	if err := refetchPrices(t.Context(), &out, cache, mkt, true); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "1 replaced") || !strings.Contains(got, "1 stubs have no history left") {
		t.Errorf("after -apply:\n%s", got)
	}
	if provider("FELLBACK") != "yahoo" {
		t.Error("not replaced with -apply")
	}
	if s, _ := cache.Get("GONE", 0); s == nil || len(s.Bars) != 1 {
		t.Error("the stub's row was touched")
	}
}
