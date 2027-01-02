package earnings_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// plannedList is a whole list: made-up companies, then the given rows.
func plannedList(rows ...string) string {
	var b strings.Builder
	b.WriteString("symbol,name,reportDate,fiscalDateEnding,estimate,currency,timeOfTheDay\r\n")
	for i := range 600 {
		fmt.Fprintf(&b, "ZZ%d,\"MADE UP, INC\",2030-01-02,2029-12-31,,USD,\r\n", i)
	}
	return b.String() + strings.Join(rows, "\r\n") + "\r\n"
}

func TestPlannedDates(t *testing.T) {
	ctx := context.Background()
	s, st, _ := open(t, weekdayAgo(3))
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format("2006-01-02") }
	asked := 0
	reply := plannedList("AAPL,APPLE,"+day(90)+",,,USD,", "AAPL,APPLE,"+day(20)+",,,USD,post-market", "BRK-B,BERKSHIRE,"+day(30)+",,,USD,")
	var fail error
	s.SetGet(func(_ context.Context, url string) ([]byte, error) {
		if !strings.Contains(url, "alphavantage") {
			return []byte(fmt.Sprintf(row, "", "")), nil
		}
		asked++
		return []byte(reply), fail
	})
	refresh := func() error { return s.RefreshUpcoming(ctx, 0) }

	if err := refresh(); err != nil || asked != 0 {
		t.Fatalf("without a key nothing is asked for: %d, %v", asked, err)
	}
	s.PlannedKey = "SECRET+1"
	for range 2 {
		if err := refresh(); err != nil {
			t.Fatal(err)
		}
	}
	if asked != 1 {
		t.Errorf("asked %d times, want once a day", asked)
	}
	if p := s.Planned(ctx, "AAPL"); p == nil || p.Date != day(20) || p.Time != "after" || p.Listed != day(0) {
		t.Errorf("AAPL: %+v", p)
	}
	if p := s.Planned(ctx, "BRK-B"); p == nil || p.Time != "unknown" {
		t.Errorf("BRK-B: %+v", p)
	}
	if p := s.Planned(ctx, "MSFT"); p != nil {
		t.Errorf("MSFT isn't listed: %+v", p)
	}

	// A bad answer leaves the good list alone, and never shows the key.
	age := func(d string) {
		if _, err := st.DB().Exec(`UPDATE earnings_planned SET listed_at = now() - $1::interval`, d); err != nil {
			t.Fatal(err)
		}
	}
	age("2 days")
	for name, c := range map[string]struct {
		reply string
		fail  error
	}{
		"limit":   {`{"Information": "our limit is 25 requests per day for SECRET+1"}`, nil},
		"cut off": {"symbol,name,reportDate\nAAPL,APPLE,2030-01-01\n", nil},
		"empty":   {"", nil},
		"network": {"", errors.New(`Get "https://www.alphavantage.co/query?apikey=SECRET%2B1": timeout`)},
	} {
		reply, fail = c.reply, c.fail
		err := refresh()
		if err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("%s: %v", name, err)
		}
		if p := s.Planned(ctx, "AAPL"); p == nil || p.Date != day(20) {
			t.Errorf("%s: the good list is gone: %+v", name, p)
		}
	}
	age("8 days")
	if p := s.Planned(ctx, "AAPL"); p != nil {
		t.Errorf("too old to go by: %+v", p)
	}
}
