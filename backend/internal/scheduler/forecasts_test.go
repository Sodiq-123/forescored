package scheduler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/model"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

type prices struct {
	series map[string]*market.Series
	down   bool
}

func (p *prices) Name() string { return "fake" }
func (p *prices) Fetch(_ context.Context, sym string) (*market.Series, error) {
	s, ok := p.series[sym]
	if !ok || p.down {
		return nil, errors.New("no answer")
	}
	c := *s
	c.FetchedAt = time.Now()
	return &c, nil
}

// upTo is a history whose last bar is on the given day.
func upTo(sym string, class market.AssetClass, zone string, last time.Time) *market.Series {
	s := &market.Series{Meta: market.Meta{Symbol: sym, Class: class, Timezone: zone, Provider: "fake"}}
	rng, p := rand.New(rand.NewPCG(1, 2)), 100.0
	for d := last.AddDate(0, 0, -1300); !d.After(last); d = d.AddDate(0, 0, 1) {
		if class != market.ClassCrypto && (d.Weekday() == time.Saturday || d.Weekday() == time.Sunday) {
			continue
		}
		p *= math.Exp(0.01 * rng.NormFloat64())
		s.Bars = append(s.Bars, market.Bar{Date: d.Format(time.DateOnly), Open: p, High: p * 1.01, Low: p * 0.99, Close: p, Volume: 1e6})
	}
	return s
}

func forecaster(t *testing.T, p *prices, at time.Time) *Scheduler {
	t.Helper()
	cache, err := market.NewDiskCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mkt := market.NewServiceWithProviders(cache, 0, log, p)
	st := store.OpenTest(t)
	return &Scheduler{Log: log, Store: st, Tracker: &tracker.Tracker{Store: st, Market: mkt, Log: log},
		Engine: &engine.Engine{Market: mkt, Config: model.DefaultConfig(), Log: log}, clock: func() time.Time { return at }}
}

func daysOf(t *testing.T, s *Scheduler) map[string]bool {
	t.Helper()
	days, err := s.Store.ForecastDays(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, d := range days {
		out[d.Symbol+" "+d.Day] = d.Made
	}
	return out
}

// A coin trades all day, so its latest price is always from a day in progress.
// The forecast must rest on the day before.
func TestForecastsComeFromAFinalClose(t *testing.T) {
	ctx := context.Background()
	today := midnight(time.Now().UTC(), 0)
	yesterday := today.AddDate(0, 0, -1).Format(time.DateOnly)
	p := &prices{series: map[string]*market.Series{"BTC-USD": upTo("BTC-USD", market.ClassCrypto, "UTC", today)}}
	s := forecaster(t, p, today.Add(6*time.Hour))
	made, next, err := s.forecastDay(ctx, "BTC-USD", "")
	if err != nil || !made || !next.Equal(midnight(today, 1).Add(settle)) {
		t.Fatalf("made %v, next %v, %v", made, next, err)
	}
	open, err := s.Store.OpenPredictions(ctx, 10)
	if err != nil || len(open) == 0 {
		t.Fatalf("%v %v", open, err)
	}
	bars := p.series["BTC-USD"].Bars
	i := slices.IndexFunc(open, func(f store.Prediction) bool { return f.Horizon == "1d" }) // the one these prices are long enough to test a range for
	if f := open[max(i, 0)]; f.AsOf != yesterday || f.Price != bars[len(bars)-2].Close || f.OnClose == nil || !*f.OnClose || f.P10 == nil || *f.P10 >= *f.P90 {
		t.Errorf("%+v", f)
	}
	if got := daysOf(t, s); len(got) != 1 || !got["BTC-USD "+yesterday] {
		t.Errorf("days %v", got)
	}
	// Asked again, as after a restart, it's done, with or without its note.
	for _, last := range []string{yesterday, ""} {
		if made, _, err := s.forecastDay(ctx, "BTC-USD", last); made || err != nil {
			t.Errorf("made again: %v %v", made, err)
		}
	}
}

func TestMissedDaysStayMissed(t *testing.T) {
	ctx := context.Background()
	today := midnight(time.Now().UTC(), 0)
	day := func(back int) string { return today.AddDate(0, 0, -back).Format(time.DateOnly) }
	p := &prices{series: map[string]*market.Series{"BTC-USD": upTo("BTC-USD", market.ClassCrypto, "UTC", today)}}
	s := forecaster(t, p, today.Add(13*time.Hour)) // past midday: too late for yesterday's close
	if err := s.Store.RecordForecastDay(ctx, "BTC-USD", day(4), today, ""); err != nil {
		t.Fatal(err)
	}
	if made, _, err := s.forecastDay(ctx, "BTC-USD", day(4)); made || err != nil {
		t.Fatalf("made %v, %v", made, err)
	}
	got := daysOf(t, s)
	if len(got) != 4 || !got["BTC-USD "+day(4)] || got["BTC-USD "+day(3)] || got["BTC-USD "+day(2)] || got["BTC-USD "+day(1)] {
		t.Errorf("days %v", got)
	}
	if err := s.Store.RecordForecastDay(ctx, "BTC-USD", day(1), today, ""); err != nil || daysOf(t, s)["BTC-USD "+day(1)] {
		t.Errorf("a missed day was filled in afterwards (%v)", err)
	}
}

func TestFailedForecastIsTriedAgain(t *testing.T) {
	ctx := context.Background()
	today := midnight(time.Now().UTC(), 0)
	p := &prices{down: true, series: map[string]*market.Series{"BTC-USD": upTo("BTC-USD", market.ClassCrypto, "UTC", today)}}
	at := today.Add(time.Hour)
	s := forecaster(t, p, at)
	s.clock = func() time.Time { return at }
	due := map[string]*owed{}
	s.forecastDue(ctx, due)
	if o := due["BTC-USD"]; o.fails != 1 || !o.next.Equal(at.Add(firstRetry)) {
		t.Fatalf("%+v", o)
	}
	p.down = false
	s.forecastDue(ctx, due) // not yet
	if len(daysOf(t, s)) != 0 {
		t.Error("tried again at once")
	}
	at = at.Add(firstRetry)
	s.forecastDue(ctx, due) // the other assets have no prices and don't hold it up
	if got := daysOf(t, s); len(got) != 1 || due["BTC-USD"].fails != 0 {
		t.Errorf("days %v", got)
	}
}

// Go's other clock stops while a Mac sleeps: a wait measured with it would be
// as long as the Mac is awake, and a laptop opened for a few minutes a day would
// never get to the end of it.
func TestWaitsGoByTheWallClock(t *testing.T) {
	if now := (&Scheduler{}).now(); strings.Contains(now.String(), " m=") {
		t.Errorf("%s would stand still during sleep", now)
	}
}

func TestTradingDays(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	at := func(d, h, m int) time.Time { return time.Date(2027, 1, d, h, m, 0, 0, ny) }
	bar := func(class market.AssetClass, zone, last string) *market.Series {
		return &market.Series{Meta: market.Meta{Class: class, Timezone: zone}, Bars: []market.Bar{{Date: last}}}
	}
	stock := bar(market.ClassEquity, "America/New_York", "2027-01-08") // a Friday
	for _, c := range []struct {
		now          time.Time
		closed, next string
	}{
		{at(8, 17, 0), "2027-01-07", "2027-01-09 00:15"},
		{at(9, 0, 5), "2027-01-07", "2027-01-09 00:15"}, // still settling
		{at(9, 0, 20), "2027-01-08", "2027-01-12 00:15"},
		{at(10, 12, 0), "2027-01-08", "2027-01-12 00:15"}, // Sunday
	} {
		if got := lastClosed(stock, c.now); got != c.closed {
			t.Errorf("last closed at %v: %s, want %s", c.now, got, c.closed)
		}
		if got := nextClose(stock, c.now).Format("2006-01-02 15:04"); got != c.next {
			t.Errorf("next close after %v: %s, want %s", c.now, got, c.next)
		}
	}
	if got := nextClose(bar(market.ClassCrypto, "UTC", "2027-01-08"), at(8, 17, 0)); !got.Equal(time.Date(2027, 1, 9, 0, 15, 0, 0, time.UTC)) {
		t.Errorf("coins close every day: %v", got)
	}

	gold := bar(market.ClassFuture, "America/New_York", "2027-01-11")
	coin := bar(market.ClassCrypto, "UTC", "2027-01-09")
	for _, c := range []struct {
		what string
		ser  *market.Series
		now  time.Time
		late bool
	}{
		{"a stock at the weekend", stock, at(10, 12, 0), false},
		{"a stock on a holiday Monday", stock, at(11, 15, 0), false},
		{"a stock once Monday has a price", bar(market.ClassEquity, "America/New_York", "2027-01-11"), at(11, 9, 40), true},
		{"gold on Monday morning", gold, at(11, 9, 0), false},
		{"gold on Monday afternoon", gold, at(11, 12, 0), true},
		{"a coin next morning", coin, time.Date(2027, 1, 9, 11, 0, 0, 0, time.UTC), false},
		{"a coin next afternoon", coin, time.Date(2027, 1, 9, 12, 0, 0, 0, time.UTC), true},
	} {
		if got := late(c.ser, c.now, "2027-01-08"); got != c.late {
			t.Errorf("%s: late %v", c.what, got)
		}
	}
}
