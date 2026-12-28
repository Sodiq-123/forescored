package market

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

// history is n daily bars ending on end, moving about 1% a day. From the bar
// dated join on, prices are level times higher, as after a bad join.
func history(provider, end string, n int, join string, level float64) *Series {
	s := &Series{Meta: Meta{Symbol: "X", Provider: provider}, FetchedAt: time.Now()}
	last, _ := time.Parse(time.DateOnly, end)
	for i := range n {
		// Prices depend on the date alone, so histories of different lengths
		// agree where they overlap.
		day := last.AddDate(0, 0, i+1-n)
		k := day.Unix() / 86400
		c := 100 * (1 + 0.01*math.Sin(float64(k)*2.1) + 0.05*math.Sin(float64(k)/90))
		date := day.Format(time.DateOnly)
		if join != "" && date >= join {
			c *= level
		}
		s.Bars = append(s.Bars, Bar{Date: date, Open: c * 0.999, High: c * 1.01, Low: c * 0.99, Close: c, Volume: 1000 + float64(k%7)})
	}
	return s
}

const lastDay = "2026-12-01"

func TestSuspect(t *testing.T) {
	clean := func() *Series { return history("yahoo", lastDay, 600, "", 1) }
	joined := func(date string, level float64, n int) *Series { return history("yahoo", lastDay, n, date, level) }
	at := func(s *Series, date string) *Bar {
		for i := range s.Bars {
			if s.Bars[i].Date == date {
				return &s.Bars[i]
			}
		}
		t.Fatalf("no bar on %s", date)
		return nil
	}
	crash := joined("2025-11-26", 0.7, 600)
	b := at(crash, "2025-11-26")
	b.Volume, b.High = b.Volume*8, b.High*1.1
	badPrint := clean()
	b = at(badPrint, "2025-11-26")
	b.Open, b.Close = b.Open*0.7, b.Close*0.7

	for _, c := range []struct {
		name string
		s    *Series
		want bool
	}{
		{"clean", clean(), false},
		{"joined where CoinGecko's year begins", joined("2025-11-26", 0.7, 600), true},
		{"joined upwards where Nasdaq's ten years begin", joined("2016-10-20", 1.25, 5000), true},
		{"same jump on a date no join can have", joined("2026-06-10", 0.7, 600), false},
		{"real crash on heavy trading", crash, false},
		{"bad print that went back", badPrint, false},
		{"fallback provider", history("nasdaq", lastDay, 600, "", 1), true},
		{"stub", history("yahoo", lastDay, 1, "", 1), true},
		{"funding rates", history("funding", lastDay, 600, "2025-11-26", 0.7), false},
	} {
		if got := Suspect(c.s); (got != "") != c.want {
			t.Errorf("%s: Suspect = %q", c.name, got)
		}
	}
}

type countingProvider struct {
	name  string
	s     *Series
	err   error
	calls int
}

func (p *countingProvider) Name() string { return p.name }
func (p *countingProvider) Fetch(context.Context, string) (*Series, error) {
	p.calls++
	return p.s, p.err
}

func TestRefetchReplacesOnlyWithSoundHistory(t *testing.T) {
	good := func() *Series { return history("yahoo", lastDay, 600, "", 1) }
	old := history("yahoo", lastDay, 600, "2025-11-26", 0.7)
	other := good() // another company on the same ticker
	for i := range other.Bars {
		other.Bars[i].Close = 50 + 3*math.Sin(float64(i)*1.3)
	}
	broken := good()
	broken.Bars[300].Close = 0
	stub := history("yahoo", lastDay, 1, "", 1)

	for _, c := range []struct {
		name    string
		old     *Series
		fresh   *Series
		err     error
		wantErr string // "" = replaced
		gone    bool   // the error says nobody has the history
	}{
		{"sound", old, good(), nil, "", false},
		{"shorter", old, history("yahoo", lastDay, 366, "", 1), nil, "would start", true},
		{"one bar", old, stub, nil, "only 1 bars", true},
		{"another company", old, other, nil, "different instrument", true},
		{"zero price", old, broken, nil, "impossible price", true},
		{"unknown symbol", old, nil, ErrNotFound, "no free provider", true},
		{"provider down", old, nil, errors.New("connection reset"), "connection reset", false},
		{"rate limited", old, nil, ErrRateLimited, "rate limited", false},
		{"stub gets its history back", stub, good(), nil, "", false},
		{"stub against another company", stub, other, nil, "different instrument", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			cache, _ := NewDiskCache(t.TempDir())
			if err := cache.Put("X", c.old); err != nil {
				t.Fatal(err)
			}
			metered := &countingProvider{name: "twelvedata", s: good()}
			s := NewServiceWithProviders(cache, time.Hour, quiet, &countingProvider{name: "yahoo", s: c.fresh, err: c.err}, metered)
			_, err := s.Refetch(t.Context(), "X", c.old)
			if metered.calls != 0 {
				t.Error("used the metered provider")
			}
			cached, _ := cache.Get("X", 0)
			if c.wantErr == "" {
				if err != nil || Suspect(cached) != "" {
					t.Errorf("err %v, cached copy: %q", err, Suspect(cached))
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) || errors.Is(err, ErrNotFound) != c.gone {
				t.Errorf("error %v, want %q (gone: %v)", err, c.wantErr, c.gone)
			}
			if Suspect(cached) != Suspect(c.old) {
				t.Error("the cached copy was replaced")
			}
		})
	}
}

func TestRefetchStopsAtRateLimit(t *testing.T) {
	cache, _ := NewDiskCache(t.TempDir())
	old := history("yahoo", lastDay, 600, "", 1)
	fallback := &countingProvider{name: "nasdaq", s: old}
	s := NewServiceWithProviders(cache, time.Hour, quiet, &countingProvider{name: "yahoo", err: ErrRateLimited}, fallback)
	if _, err := s.Refetch(t.Context(), "X", old); !errors.Is(err, ErrRateLimited) || fallback.calls != 0 {
		t.Errorf("err %v, fallback asked %d times", err, fallback.calls)
	}
}

// Yahoo answers with one bar once a company is delisted. In the real cache this
// cut KVUE from 876 bars to one.
func TestStubNeverReplacesHistory(t *testing.T) {
	day := func(ago int) string { return time.Now().UTC().AddDate(0, 0, -ago).Format(time.DateOnly) }
	for _, c := range []struct {
		name      string
		last      string // last stored bar
		wantEnded string
		wantCalls int // full downloads over two runs
	}{
		{"delisted", day(40), day(40), 1},
		{"one bad answer about a stock that still trades", day(2), "", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			cache, _ := NewDiskCache(t.TempDir())
			old := history("yahoo", c.last, 600, "", 1)
			old.FetchedAt = time.Now().Add(-48 * time.Hour)
			if err := cache.Put("X", old); err != nil {
				t.Fatal(err)
			}
			stub := history("yahoo", c.last, 1, "", 1)
			p := &fakeRecent{full: stub, recent: stub}
			s := NewServiceWithProviders(cache, time.Hour, quiet, p)
			for range 2 {
				got, err := s.Series(t.Context(), "X", true)
				if err != nil || len(got.Bars) != 600 || got.Meta.Ended != c.wantEnded {
					t.Fatalf("err %v, %d bars, ended %q", err, len(got.Bars), got.Meta.Ended)
				}
			}
			if p.fullCalls != c.wantCalls {
				t.Errorf("%d downloads in two runs, want %d", p.fullCalls, c.wantCalls)
			}
			if cached, _ := cache.Get("X", 0); len(cached.Bars) != 600 {
				t.Errorf("cache now holds %d bars", len(cached.Bars))
			}
		})
	}
}
