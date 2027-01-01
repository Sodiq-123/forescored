package market

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"
)

type fakeRecent struct {
	full, recent *Series
	fullCalls    int
}

func (f *fakeRecent) Name() string { return "yahoo" }
func (f *fakeRecent) Fetch(context.Context, string) (*Series, error) {
	f.fullCalls++
	return f.full, nil
}
func (f *fakeRecent) FetchRecent(context.Context, string, time.Time) (*Series, error) {
	return f.recent, nil
}

func series(n int, scale float64) *Series {
	s := &Series{Meta: Meta{Symbol: "X", Provider: "yahoo"}, FetchedAt: time.Now().Add(-48 * time.Hour)}
	d := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		s.Bars = append(s.Bars, Bar{Date: d.AddDate(0, 0, i).Format("2006-01-02"), Close: scale * float64(100+i)})
	}
	return s
}

func TestTopUp(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, tc := range []struct {
		name        string
		recentScale float64
		wantFull    bool
	}{{"matching history is topped up", 1, false}, {"re-adjusted history is refetched", 0.98, true}} {
		t.Run(tc.name, func(t *testing.T) {
			cache, _ := NewDiskCache(t.TempDir())
			_ = cache.Put("X", series(100, 1))
			recent := series(110, tc.recentScale)
			recent.Bars = recent.Bars[80:] // last 30 bars, 10 of them new
			p := &fakeRecent{full: series(110, 1), recent: recent}
			s := NewServiceWithProviders(cache, time.Hour, log, p)
			got, err := s.Series(context.Background(), "X", false)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Bars) != 110 || (p.fullCalls == 1) != tc.wantFull {
				t.Fatalf("bars=%d fullCalls=%d", len(got.Bars), p.fullCalls)
			}
			if fmt.Sprint(got.Last().Close) != "209" {
				t.Fatalf("last close %v", got.Last().Close)
			}
		})
	}
}

func TestCoarseDataRejected(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	coarse := series(200, 1)
	for i := range coarse.Bars {
		coarse.Bars[i].Close = float64(4 + (i/10)%2) // flat 90% of the time
	}
	if !Coarse(coarse) || Coarse(series(200, 1)) {
		t.Fatal("Coarse misclassified")
	}
	cache, _ := NewDiskCache(t.TempDir())
	_ = cache.Put("X", coarse) // stale bad data in cache must not be served
	good := &fakeRecent{full: series(150, 1)}
	bad := &fakeProvider{name: "yahoo", s: coarse}
	s := NewServiceWithProviders(cache, time.Hour, log, bad, &namedProvider{name: "coingecko", p: good})
	got, err := s.Series(context.Background(), "X", true)
	if err != nil || Coarse(got) || len(got.Bars) != 150 {
		t.Fatalf("expected the clean fallback series, got err=%v bars=%d", err, len(got.Bars))
	}
}

type fakeProvider struct {
	name string
	s    *Series
}

func (f *fakeProvider) Name() string                                   { return f.name }
func (f *fakeProvider) Fetch(context.Context, string) (*Series, error) { return f.s, nil }

type namedProvider struct {
	name string
	p    *fakeRecent
}

func (n *namedProvider) Name() string { return n.name }
func (n *namedProvider) Fetch(ctx context.Context, s string) (*Series, error) {
	return n.p.Fetch(ctx, s)
}

// A coin's price read at 23:18 isn't its close, even when the provider leaves
// that day out after midnight and the stored price is all there is.
func TestEarlyPriceIsNotAClose(t *testing.T) {
	now := time.Now().UTC()
	cached := &Series{Meta: Meta{Symbol: "X-USD", Provider: "yahoo", Timezone: "UTC"}, FetchedAt: now.AddDate(0, 0, -1)}
	for i := 60; i >= 1; i-- { // the last bar is of the day it was read
		cached.Bars = append(cached.Bars, Bar{Date: now.AddDate(0, 0, -i).Format(time.DateOnly), Close: float64(200 - i)})
	}
	day := cached.Last().Date
	today := Bar{Date: now.Format(time.DateOnly), Close: 205}
	before := cached.Bars[30:59]
	answer := func(bars ...Bar) *Series {
		return &Series{Meta: cached.Meta, FetchedAt: now, Bars: append(append([]Bar(nil), before...), bars...)}
	}
	for _, full := range []bool{false, true} { // topped up, or spliced to a fallback's short history
		cache, _ := NewDiskCache(t.TempDir())
		_ = cache.Put("X-USD", cached)
		p := &fakeRecent{}
		s := NewServiceWithProviders(cache, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)), p)
		if full {
			s.providers = []Provider{&fakeProvider{name: "fallback", s: answer()}}
		}
		get := func(a *Series) *Series {
			p.recent = a
			if full {
				s.providers[0].(*fakeProvider).s = a
			}
			got, err := s.Series(t.Context(), "X-USD", true)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		for _, a := range []*Series{answer(), answer(today), answer(today)} { // left out, even once the next day has a price
			got := get(a)
			if i := got.LastFinal(); got.Bars[i].Date >= day {
				t.Errorf("fallback %v: %s counts as closed with an early price", full, got.Bars[i].Date)
			}
		}
		got := get(answer(Bar{Date: day, Close: 202}, today))
		if b := got.Bars[got.LastFinal()]; b.Date != day || b.Close != 202 || len(got.Meta.Early) != 0 {
			t.Errorf("fallback %v: the close arrived but the last one is %+v, early %v", full, b, got.Meta.Early)
		}
	}
}

// A day the provider left out comes back in a later answer, and then goes in.
func TestMissingDayIsFilledIn(t *testing.T) {
	now := time.Now().UTC()
	bar := func(ago int) Bar {
		return Bar{Date: now.AddDate(0, 0, -ago).Format(time.DateOnly), Close: float64(200 - ago)}
	}
	cached := &Series{Meta: Meta{Symbol: "X-USD", Provider: "yahoo"}, FetchedAt: now.Add(-time.Hour)}
	recent := &Series{Meta: cached.Meta, FetchedAt: now}
	for ago := 60; ago >= 0; ago-- {
		if ago != 1 { // yesterday was left out, today is there
			cached.Bars = append(cached.Bars, bar(ago))
		}
		if ago < 20 {
			recent.Bars = append(recent.Bars, bar(ago))
		}
	}
	for name, p := range map[string]Provider{"topped up": &fakeRecent{recent: recent}, "spliced": &fakeProvider{name: "fallback", s: recent}} {
		cache, _ := NewDiskCache(t.TempDir())
		_ = cache.Put("X-USD", cached)
		got, err := NewServiceWithProviders(cache, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)), p).Series(t.Context(), "X-USD", true)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(got.Bars); n != 61 || got.Bars[n-2].Date != bar(1).Date || got.Bars[n-1].Date != bar(0).Date {
			t.Errorf("%s: %d days, ending %v", name, n, got.Bars[n-3:])
		}
	}
}
