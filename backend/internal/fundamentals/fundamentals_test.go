package fundamentals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"strings"
	"testing"
	"time"
)

func doc(t *testing.T, tags map[string][]fact) []byte {
	g := map[string]any{}
	for k, fs := range tags {
		g[k] = map[string]any{"units": map[string]any{"USD": fs}}
	}
	b, err := json.Marshal(map[string]any{"entityName": "Test Co", "facts": map[string]any{"us-gaap": g}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseQuartersYTDAndPointInTime(t *testing.T) {
	// Fiscal year = calendar year. Revenue reported per quarter (Q1-Q3) and
	// for the year (so Q4 = year - 9-month YTD); cash flow only as YTD.
	var rev, ocf []fact
	for y := 2021; y <= 2022; y++ {
		ys := func(m, d int) string {
			return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		}
		base := float64(100 * (y - 2020)) // 100 per quarter in 2021, 200 in 2022
		rev = append(rev,
			fact{ys(1, 1), ys(3, 31), base, ys(5, 1), "10-Q"},
			fact{ys(4, 1), ys(6, 30), base, ys(8, 1), "10-Q"},
			fact{ys(7, 1), ys(9, 30), base, ys(11, 1), "10-Q"},
			fact{ys(1, 1), ys(9, 30), 3 * base, ys(11, 1), "10-Q"},
			fact{ys(1, 1), ys(12, 31), 4 * base, time.Date(y+1, 2, 15, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), "10-K"},
		)
		ocf = append(ocf,
			fact{ys(1, 1), ys(3, 31), 10, ys(5, 1), "10-Q"},
			fact{ys(1, 1), ys(6, 30), 20, ys(8, 1), "10-Q"},
			fact{ys(1, 1), ys(9, 30), 30, ys(11, 1), "10-Q"},
			fact{ys(1, 1), ys(12, 31), 40, time.Date(y+1, 2, 15, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), "10-K"},
		)
	}
	// A later restatement of 2021 revenue must not leak into the past.
	rev = append(rev, fact{"2021-01-01", "2021-12-31", 999, "2023-02-15", "10-K"})
	c, err := Parse(doc(t, map[string][]fact{"Revenues": rev, "NetCashProvidedByUsedInOperatingActivities": ocf, "NetIncomeLoss": rev}))
	if err != nil {
		t.Fatal(err)
	}
	var fy21, fy22 *Quarter
	for i := range c.Quarters {
		switch c.Quarters[i].End {
		case "2021-12-31":
			fy21 = &c.Quarters[i]
		case "2022-12-31":
			fy22 = &c.Quarters[i]
		}
	}
	if fy21 == nil || fy21.Revenue != 400 || fy21.OCF != 40 || fy21.Known != "2022-02-15" {
		t.Fatalf("FY2021 TTM wrong: %+v", fy21)
	}
	if fy22 == nil || fy22.Revenue != 800 || fy22.OCF != 40 {
		t.Fatalf("FY2022 TTM wrong: %+v", fy22)
	}
	if q := c.KnownAt("2023-02-01"); q == nil || q.End != "2022-09-30" {
		t.Errorf("before the 10-K is filed, the latest known quarter is Q3: %+v", q)
	}
}

func series(start string, closes []float64) Prices {
	t0, _ := time.Parse("2006-01-02", start)
	p := Prices{}
	for i, c := range closes {
		p.Dates = append(p.Dates, t0.AddDate(0, 0, i).Format("2006-01-02"))
		p.Closes = append(p.Closes, c)
	}
	return p
}

func company(rev0, rev1, ni0, ni1 float64) *Company {
	return &Company{Symbol: "X", Quarters: []Quarter{
		{End: "2020-03-31", Known: "2020-05-01", Revenue: rev0, OpIncome: ni0, NetIncome: ni0, FCF: ni0, Shares: 100, Debt: 50},
		{End: "2021-12-31", Known: "2022-02-01", Revenue: rev1, OpIncome: ni1, NetIncome: ni1, FCF: ni1, Shares: 100, Debt: 55},
	}}
}

func TestComparePattern(t *testing.T) {
	// Price peaks at 100 in mid-2020 and falls to 70 by 2022.
	closes := make([]float64, 800)
	for i := range closes {
		closes[i] = 100 - 30*math.Max(0, float64(i-100))/700
	}
	p := series("2020-06-01", closes)
	last := len(closes) - 1
	c := Compare(company(1000, 1200, 100, 130), p, last, DefaultRules)
	if c == nil || !c.Signal {
		t.Fatalf("revenue +20%%, profit +30%%, price -30%%: should signal, got %+v", c)
	}
	if math.Abs(c.PEThen-100*100/100.0) > 1e-9 || c.PENow >= c.PEThen {
		t.Errorf("P/E should fall: then %.2f now %.2f", c.PEThen, c.PENow)
	}
	if c := Compare(company(1000, 1200, 100, 90), p, last, DefaultRules); c == nil || c.Signal {
		t.Error("falling profit must not signal")
	}
}

func TestBacktestFindsPlantedEdge(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	mk := func(edge bool, seed int) Item {
		n := 2400
		closes := make([]float64, n)
		closes[0] = 100
		for i := 1; i < n; i++ {
			drift := 0.0
			// Every stock dips 30% in its first two years; the "good" ones
			// then rally hard.
			if i > 300 && i < 600 {
				drift = -0.0012
			}
			if edge && i >= 620 {
				drift = 0.002
			}
			closes[i] = closes[i-1] * math.Exp(drift+0.01*rng.NormFloat64())
		}
		rev1, ni1 := 1000.0, 90.0
		if edge {
			rev1, ni1 = 1300, 150
		}
		c := &Company{Symbol: "S", Quarters: []Quarter{
			{End: "2010-03-31", Known: "2010-04-30", Revenue: 1000, OpIncome: 100, NetIncome: 100, FCF: 100, Shares: 1, Debt: 10},
			{End: "2011-06-30", Known: "2011-08-01", Revenue: rev1, OpIncome: ni1, NetIncome: ni1, FCF: ni1, Shares: 1, Debt: 10},
		}}
		return Item{Company: c, Prices: series("2010-01-01", closes)}
	}
	var items []Item
	for i := 0; i < 60; i++ {
		items = append(items, mk(i%3 == 0, i))
	}
	bt := RunBacktest(items, DefaultRules, "2010-01-01")
	if bt.Groups["signal"].N == 0 || bt.Groups["signal"].Excess12m <= bt.Groups["dip_only"].Excess12m {
		t.Fatalf("planted edge not found: %+v", bt.Groups)
	}
	if bt.Portfolio.MeanExcess <= 0 {
		t.Errorf("portfolio should beat the universe: %+v", bt.Portfolio)
	}
}

func TestComparisonJSONWithNaN(t *testing.T) {
	c := Comparison{Date: "2026-01-01", RevenueChange: math.NaN(), PENow: 12.5, Checks: []Check{{"x", true, "y"}}}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var back Comparison
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if !math.IsNaN(back.RevenueChange) || back.PENow != 12.5 || back.Date != "2026-01-01" || len(back.Checks) != 1 {
		t.Errorf("round trip: %s -> %+v", b, back)
	}
}

func quarterAt(c *Company, end string) *Quarter {
	for i := range c.Quarters {
		if c.Quarters[i].End == end {
			return &c.Quarters[i]
		}
	}
	return nil
}

var calendarQuarters = [4][3]string{{"01-01", "03-31", "05-01"}, {"04-01", "06-30", "08-01"}, {"07-01", "09-30", "11-01"}, {"10-01", "12-31", ""}}

// quarterly reports val for each quarter of year, filed about a month later.
func quarterly(year int, val float64, filedYears int) []fact {
	var out []fact
	for _, q := range calendarQuarters {
		y, f, form := fmt.Sprint(year), fmt.Sprintf("%d-%s", year+filedYears, q[2]), "10-Q"
		if q[2] == "" {
			f, form = fmt.Sprintf("%d-02-15", year+1+filedYears), "10-K"
		}
		out = append(out, fact{y + "-" + q[0], y + "-" + q[1], val, f, form})
	}
	return out
}

// When a company moves to a new XBRL tag, next year's filings repeat last
// year's figures under it. The originals, filed a year earlier, must win.
func TestTagChangeKeepsFirstFiling(t *testing.T) {
	c, err := Parse(doc(t, map[string][]fact{
		"SalesRevenueNet": quarterly(2017, 100, 0),
		"RevenueFromContractWithCustomerExcludingAssessedTax": append(quarterly(2017, 90, 1), quarterly(2018, 110, 0)...),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if q := quarterAt(c, "2017-12-31"); q == nil || q.Revenue != 400 || q.Known != "2018-02-15" {
		t.Errorf("FY2017 should be 400 known 2018-02-15, got %+v", q)
	}
	if q := quarterAt(c, "2018-12-31"); q == nil || q.Revenue != 440 {
		t.Errorf("FY2018 should be 440, got %+v", q)
	}
}

// Q4 follows from the 10-K (year minus nine months). A direct Q4 figure tagged
// only in the next 10-K must not delay it by a year.
func TestLateComparativeDoesNotDelayQuarter(t *testing.T) {
	ni := append(quarterly(2020, 10, 0)[:3],
		fact{"2020-01-01", "2020-09-30", 30, "2020-11-01", "10-Q"},
		fact{"2020-01-01", "2020-12-31", 40, "2021-02-15", "10-K"},
		fact{"2020-10-01", "2020-12-31", 11, "2022-02-15", "10-K"})
	c, err := Parse(doc(t, map[string][]fact{"NetIncomeLoss": ni}))
	if err != nil {
		t.Fatal(err)
	}
	if q := quarterAt(c, "2020-12-31"); q == nil || q.NetIncome != 40 || q.Known != "2021-02-15" {
		t.Errorf("FY2020 should be 40 known 2021-02-15, got %+v", q)
	}
}

// Costco, Kroger and PepsiCo have three 12-week quarters and one of 16 or 17.
func TestSixteenWeekQuarter(t *testing.T) {
	day := func(n int) string { return addDays("2023-01-02", n) }
	c, err := Parse(doc(t, map[string][]fact{"Revenues": {
		{day(0), day(83), 12, day(110), "10-Q"},
		{day(84), day(167), 12, day(194), "10-Q"},
		{day(168), day(251), 12, day(278), "10-Q"},
		{day(0), day(251), 36, day(278), "10-Q"},
		{day(0), day(363), 52, day(400), "10-K"},
	}}))
	if err != nil {
		t.Fatal(err)
	}
	if q := quarterAt(c, day(363)); q == nil || q.Revenue != 52 {
		t.Errorf("52-week year lost: %+v", q)
	}
}

func TestBalanceSheetFiledLaterIsNotUsed(t *testing.T) {
	g := map[string]any{
		"NetIncomeLoss": map[string]any{"units": map[string]any{"USD": quarterly(2020, 10, 0)}},
		"LongTermDebt": map[string]any{"units": map[string]any{"USD": []map[string]any{
			{"end": "2020-12-31", "val": 500, "filed": "2022-02-15", "form": "10-K"}}}},
	}
	b, _ := json.Marshal(map[string]any{"facts": map[string]any{"us-gaap": g}})
	c, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if q := quarterAt(c, "2020-12-31"); q == nil || !math.IsNaN(q.Debt) {
		t.Errorf("debt first filed in 2022 used by a quarter known in 2021: %+v", q)
	}
}

func TestCompareSaysAboveWhenAbove(t *testing.T) {
	closes := make([]float64, 800)
	for i := range closes {
		closes[i] = 100
	}
	closes[799] = 105
	c := Compare(company(1000, 1200, 100, 130), series("2020-06-01", closes), 799, DefaultRules)
	if c == nil || !strings.HasPrefix(c.Checks[0].Detail, "5% above") {
		t.Errorf("price 5%% over the old high described as %q", c.Checks[0].Detail)
	}
}

// Months with too few stocks are skipped; the curve's dates must skip them too.
func TestBacktestDatesMatchReturns(t *testing.T) {
	closes := make([]float64, 1500)
	for i := range closes {
		closes[i] = 100 + float64(i%7)
	}
	var items []Item
	for i := 0; i < 25; i++ {
		c := company(1000, 1200, 100, 130)
		items = append(items, Item{Company: c, Prices: series("2020-06-01", closes)})
	}
	bt := RunBacktest(items, DefaultRules, "2020-01-01")
	if d := bt.Portfolio.Dates; len(d) == 0 || d[0] != bt.From || d[len(d)-1] != bt.To {
		t.Errorf("curve dated %v, tested %s to %s", d, bt.From, bt.To)
	}
}

type noCache struct{}

func (noCache) LoadFundamentals(context.Context, string) (*Company, error) { return nil, nil }
func (noCache) SaveFundamentals(context.Context, *Company) error           { return nil }
func (noCache) Setting(context.Context, string, any) (bool, error)         { return false, nil }
func (noCache) SetSetting(context.Context, string, any) error              { return nil }

func TestGetStopsWaitingWhenCancelled(t *testing.T) {
	s := NewService(noCache{}, "test")
	s.next = time.Now().Add(time.Hour)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := s.Get(ctx, "AAPL", false); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("want the context's error, got %v", err)
	}
}

// A filing counts from the close of the next trading day: most arrive after
// the market has closed on the day they are filed.
func TestFilingCountsFromNextTradingDay(t *testing.T) {
	c := &Company{Quarters: []Quarter{
		{End: "2020-09-30", Known: "2020-11-02"},
		{End: "2020-12-31", Known: "2021-02-05"}, // a Friday
	}}
	for _, x := range []struct{ date, want string }{
		{"2021-02-04", "2020-09-30"},
		{"2021-02-05", "2020-09-30"}, // the day it was filed
		{"2021-02-08", "2020-12-31"}, // Monday, the next trading day
	} {
		if q := c.KnownAt(x.date); q == nil || q.End != x.want {
			t.Errorf("at the close of %s: got %+v, want the quarter to %s", x.date, q, x.want)
		}
	}

	// The same through the pattern itself.
	closes := make([]float64, 800)
	for i := range closes {
		closes[i] = 100 - 30*math.Max(0, float64(i-100))/700
	}
	p := series("2020-06-01", closes)
	_, filed := p.At("2022-02-01")
	if cmp := Compare(company(1000, 1200, 100, 130), p, filed, DefaultRules); cmp != nil {
		t.Errorf("new figures used at the close of their filing day: %+v", cmp)
	}
	if cmp := Compare(company(1000, 1200, 100, 130), p, filed+1, DefaultRules); cmp == nil || cmp.NowQuarter != "2021-12-31" {
		t.Errorf("new figures not used the day after filing: %+v", cmp)
	}
}

// A stock always near its high never gives the pattern anything to compare,
// but it is still part of what the average stock earned.
func TestSteadyRisersCountInTheAverage(t *testing.T) {
	const n, pairs = 1500, 15
	flat, riser := make([]float64, n), make([]float64, n)
	for i := range flat {
		flat[i], riser[i] = 100, 100*math.Pow(1.001, float64(i))
	}
	var items []Item
	for range pairs {
		items = append(items,
			Item{Company: company(1000, 1200, 100, 130), Prices: series("2020-06-01", flat)},
			Item{Company: company(1000, 1200, 100, 130), Prices: series("2020-06-01", riser)})
	}
	bt := RunBacktest(items, DefaultRules, "2020-01-01")
	if want := 2 * pairs * bt.Months; bt.Months == 0 || bt.Groups["all"].N != want {
		t.Fatalf("%d cases over %d months, want %d", bt.Groups["all"].N, bt.Months, want)
	}
	want := (math.Pow(1.001, 21) - 1) / 2 // half the stocks rise, half stand still
	if got := bt.Portfolio.Bench[0] - 1; math.Abs(got-want) > 1e-9 {
		t.Errorf("average stock's first month %.4f, want %.4f", got, want)
	}
}

type memCache struct {
	noCache
	stored *Company
}

func (m *memCache) LoadFundamentals(context.Context, string) (*Company, error) { return m.stored, nil }
func (m *memCache) SaveFundamentals(_ context.Context, c *Company) error {
	m.stored = c
	return nil
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// secStub answers for the SEC: bodies by company number, otherwise a 404.
func secStub(cache Cache, symbol string, cik int, bodies map[int][]byte, fail error) *Service {
	s := NewService(cache, "test")
	s.ciks, s.ciksAt = map[string]cikEntry{symbol: {cik, symbol}}, time.Now()
	s.http = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if fail != nil {
			return nil, fail
		}
		for n, b := range bodies {
			if strings.Contains(r.URL.Path, fmt.Sprintf("CIK%010d", n)) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
			}
		}
		return &http.Response{StatusCode: 404, Body: http.NoBody}, nil
	})}
	return s
}

func revenueQuarters(first, last int) []fact {
	all := []fact{
		{"2024-01-01", "2024-03-31", 10, "2024-05-01", "10-Q"},
		{"2024-04-01", "2024-06-30", 11, "2024-08-01", "10-Q"},
		{"2024-07-01", "2024-09-30", 12, "2024-11-01", "10-Q"},
		{"2024-10-01", "2024-12-31", 13, "2025-02-01", "10-K"},
		{"2025-01-01", "2025-03-31", 14, "2025-05-01", "10-Q"},
	}
	return all[first:last]
}

// A new holding company starts with no history of its own: the quarters filed
// under the old number count, and year totals span the change.
func TestReorganisedCompanyKeepsItsHistory(t *testing.T) {
	const xom, before = 2115436, 34088
	old := doc(t, map[string][]fact{"Revenues": revenueQuarters(0, 4)})
	for name, tc := range map[string]struct {
		bodies map[int][]byte
		want   []float64
	}{
		"no filings yet": {map[int][]byte{before: old}, []float64{46}},
		"first quarter filed": {map[int][]byte{before: old,
			xom: doc(t, map[string][]fact{"Revenues": revenueQuarters(4, 5)})}, []float64{46, 50}},
	} {
		t.Run(name, func(t *testing.T) {
			c, err := secStub(&memCache{}, "XOM", xom, tc.bodies, nil).Get(t.Context(), "XOM", false)
			if err != nil {
				t.Fatal(err)
			}
			var got []float64
			for _, q := range c.Quarters {
				got = append(got, q.Revenue)
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) || c.CIK != xom {
				t.Errorf("got %v under %d, want %v", got, c.CIK, tc.want)
			}
		})
	}
}

func TestFailedDownloadKeepsStoredFilings(t *testing.T) {
	down := errors.New("connection reset")
	stored := func(cik int) *memCache { return &memCache{stored: &Company{CIK: cik, Quarters: make([]Quarter, 9)}} }
	if c, err := secStub(stored(5), "ABC", 5, nil, down).Get(t.Context(), "ABC", false); err != nil || len(c.Quarters) != 9 {
		t.Errorf("stored copy not used: %v, %v", c, err)
	}
	if _, err := secStub(stored(5), "ABC", 6, nil, down).Get(t.Context(), "ABC", false); err == nil {
		t.Error("the ticker's previous owner was served")
	}
}
