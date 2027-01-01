package market

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// copperDays answers like Yahoo's chart for a future: 40 traded weekdays and a
// last day with a price but no volume, high or low.
func copperDays(w http.ResponseWriter, _ *http.Request) {
	var ts, traded, vol, cl []string
	d := time.Date(2026, 11, 5, 5, 0, 0, 0, time.UTC)
	for len(ts) < 41 {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			ts, traded, vol, cl = append(ts, fmt.Sprint(d.Unix())), append(traded, fmt.Sprintf("5.%d3", 400+len(ts))), append(vol, "1483"), append(cl, fmt.Sprintf("5.%d5", 400+len(ts)))
		}
		d = d.AddDate(0, 0, 1)
	}
	traded[40], vol[40], cl[40] = "0", "0", "6.026"
	j := func(x []string) string { return "[" + strings.Join(x, ",") + "]" }
	fmt.Fprintf(w, `{"chart":{"result":[{"meta":{"symbol":"HG=F","instrumentType":"FUTURE","currency":"USD","regularMarketPrice":6.026,"regularMarketTime":%s,"gmtoffset":-18000,"exchangeTimezoneName":"America/New_York"},
		"timestamp":%s,"indicators":{"quote":[{"open":%s,"high":%s,"low":%s,"close":%s,"volume":%s}]}}]}}`,
		ts[40], j(ts), j(traded), j(traded), j(traded), j(cl), j(vol))
}

// Copper rose 10% on the last day of 2026, as did the fund that holds it and
// the shares of its miners. A rule that took such a day for a mistake showed
// yesterday's price as today's.
func TestAFuturesDayWithoutVolumeIsReal(t *testing.T) {
	y := &Yahoo{c: fakePolite(t, copperDays), hosts: []string{"yahoo.test"}}
	s, err := y.Fetch(t.Context(), "HG=F")
	if err != nil {
		t.Fatal(err)
	}
	last := s.Last()
	if len(s.Bars) != 41 || last.Close != 6.026 || last.Low != 6.026 || last.High != 6.026 || s.Meta.Price != 6.026 {
		t.Errorf("%d days, the last %+v, price %v", len(s.Bars), last, s.Meta.Price)
	}
}
