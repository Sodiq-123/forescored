package earnings_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/store"
)

const row = `{"data":{"rows":[{"symbol":"AAPL","time":"time-after-hours","eps":"%s","epsForecast":"$1.00","surprise":"%s","fiscalQuarterEnding":"Mar/2026"}]},"status":{"rCode":200}}`

// calendar answers for Nasdaq and remembers which days were asked for.
type calendar struct {
	mu    sync.Mutex
	reply string
	asked map[string]int
}

func (c *calendar) get(_ context.Context, url string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked[url[strings.Index(url, "date=")+5:]]++
	return []byte(c.reply), nil
}

func weekdayAgo(days int) string {
	d := time.Now().UTC().AddDate(0, 0, -days)
	for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = d.AddDate(0, 0, -1)
	}
	return d.Format("2006-01-02")
}

func open(t *testing.T, from string) (*earnings.Service, *store.Store, *calendar) {
	t.Helper()
	st := store.OpenTest(t)
	s, err := earnings.New(st.DB(), from, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	c := &calendar{asked: map[string]int{}}
	s.SetGet(c.get)
	return s, st, c
}

// A day downloaded while its report was still upcoming is downloaded again
// once results are in, even after the server was off for weeks.
func TestBackfillReturnsForResults(t *testing.T) {
	ctx := context.Background()
	day := weekdayAgo(20)
	s, st, c := open(t, day)
	c.reply = fmt.Sprintf(row, "", "")
	if err := s.Backfill(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE earnings_days SET fetched_at = date - 10 WHERE date = $1`, day); err != nil {
		t.Fatal(err)
	}
	clear(c.asked)
	c.reply = fmt.Sprintf(row, "$1.10", "10")
	if err := s.Backfill(ctx); err != nil {
		t.Fatal(err)
	}
	if len(c.asked) != 1 || c.asked[day] != 1 {
		t.Errorf("only the unsettled day needs another look: %v", c.asked)
	}
	evs, ok := s.Events(ctx, "AAPL")
	if !ok || len(evs) == 0 || evs[0].Date != day || evs[0].EPS != 1.1 {
		t.Fatalf("result missing: %v %+v", ok, evs)
	}
	p := s.Progress()
	if p.DaysDone != p.DaysTotal {
		t.Errorf("progress %d/%d", p.DaysDone, p.DaysTotal)
	}
	if err := s.RefreshUpcoming(ctx, 5); err != nil {
		t.Fatal(err)
	}
	if after := s.Progress(); after.DaysDone > after.DaysTotal {
		t.Errorf("routine refreshes aren't backfill progress: %d/%d", after.DaysDone, after.DaysTotal)
	}
}

// Nasdaq's own failures come as HTTP 200; they must not erase stored results.
func TestSoftFailureKeepsResults(t *testing.T) {
	ctx := context.Background()
	s, _, c := open(t, weekdayAgo(3))
	c.reply = fmt.Sprintf(row, "$1.10", "10")
	if err := s.RefreshUpcoming(ctx, 0); err != nil {
		t.Fatal(err)
	}
	before, _ := s.Events(ctx, "AAPL")
	c.reply = `{"data":null,"status":{"rCode":400}}`
	if err := s.RefreshUpcoming(ctx, 0); err == nil {
		t.Error("the failure must be reported")
	}
	after, _ := s.Events(ctx, "AAPL")
	if len(before) == 0 || len(after) != len(before) || math.IsNaN(after[0].EPS) {
		t.Errorf("had %d results, now %d", len(before), len(after))
	}
}

// The day's forecasts wait for this, so a calendar that never answers can't hold them up for long.
func TestUpcomingGivesUp(t *testing.T) {
	defer earnings.SetUpcomingLimit(100 * time.Millisecond)()
	s, _, _ := open(t, weekdayAgo(3))
	var mu sync.Mutex
	first := ""
	s.SetGet(func(ctx context.Context, url string) ([]byte, error) {
		day := url[strings.Index(url, "date=")+5:]
		mu.Lock()
		if first == "" || day < first {
			first = day
		}
		mu.Unlock()
		<-ctx.Done()
		return nil, ctx.Err()
	})
	start := time.Now()
	if err := s.RefreshUpcoming(context.Background(), 45); err == nil {
		t.Error("the failure must be reported")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("gave up after %s", took)
	}
	if today := time.Now().UTC().Format("2006-01-02"); first >= today {
		t.Errorf("started at %s, not with the past week", first)
	}
}

// "Covered, with no reports" is a real model input; a failed read isn't that.
func TestEventsReadFailureIsNotCovered(t *testing.T) {
	s, _, _ := open(t, weekdayAgo(3))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if evs, covered := s.Events(ctx, "AAPL"); covered || evs != nil {
		t.Errorf("covered %v events %v", covered, evs)
	}
}

// Only days downloaded lately count as checked, and an old download's dates are marked as such.
func TestCheckedToStopsAtWhatIsOld(t *testing.T) {
	ctx := context.Background()
	s, st, c := open(t, weekdayAgo(3))
	today := time.Now().UTC().Format("2006-01-02")
	if got := s.CheckedTo(ctx, today, 30); got != "" {
		t.Errorf("nothing was downloaded, yet checked to %s", got)
	}
	c.reply = fmt.Sprintf(row, "", "")
	if err := s.RefreshUpcoming(ctx, 30); err != nil {
		t.Fatal(err)
	}
	full := s.CheckedTo(ctx, today, 30)
	if full < time.Now().UTC().AddDate(0, 0, 27).Format("2006-01-02") {
		t.Fatalf("checked to %s", full)
	}
	old := time.Now().UTC().AddDate(0, 0, 14).Format("2006-01-02")
	if _, err := st.DB().Exec(`UPDATE earnings_days SET fetched_at = now() - interval '35 days' WHERE date >= $1`, old); err != nil {
		t.Fatal(err)
	}
	if got := s.CheckedTo(ctx, today, 30); got == "" || got >= old {
		t.Errorf("checked to %s, though days from %s are old", got, old)
	}
	evs, _ := s.Events(ctx, "AAPL")
	for _, e := range evs {
		if e.Stale != (e.Date >= old) || e.Listed == "" {
			t.Errorf("%+v, stale from %s", e, old)
		}
	}
	// One day that failed to download ends it too.
	if _, err := st.DB().Exec(`DELETE FROM earnings_days WHERE date > $1`, today); err != nil {
		t.Fatal(err)
	}
	if got := s.CheckedTo(ctx, today, 30); got > today {
		t.Errorf("checked past a missing day, to %s", got)
	}
}
