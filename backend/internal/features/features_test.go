package features

import (
	"math"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/market"
)

func TestAlignLag(t *testing.T) {
	ext := &market.Series{Bars: []market.Bar{{Date: "2024-01-02", Close: 1}, {Date: "2024-01-03", Close: 2}, {Date: "2024-01-05", Close: 3}}}
	dates := []string{"2024-01-01", "2024-01-03", "2024-01-04", "2024-01-05"}
	same := Align(dates, ext, 0)
	lag := Align(dates, ext, 1)
	if !math.IsNaN(same[0]) || same[1] != 2 || same[2] != 2 || same[3] != 3 {
		t.Fatalf("lag0 wrong: %v", same)
	}
	// With lag 1, a same-date external close must never be visible.
	if lag[1] != 1 || lag[2] != 2 || lag[3] != 2 {
		t.Fatalf("lag1 wrong: %v", lag)
	}
}

func TestEarningsColumns(t *testing.T) {
	n := 400
	dates := make([]string, n)
	c := make([]float64, n)
	vol := make([]float64, n)
	d := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range dates {
		dates[i] = d.Format("2006-01-02")
		d = d.AddDate(0, 0, 1)
		c[i] = 100
		vol[i] = 0.01
	}
	// A pre-market beat on bar 300 with a +8% jump.
	for i := 300; i < n; i++ {
		c[i] = 108
	}
	in := &EarningsInput{CoveredFrom: dates[0], Events: []EarningsEvent{
		{Date: dates[300], Time: "pre", Surprise: 20},
		{Date: dates[380], Time: "after", Surprise: math.NaN()},
	}}
	soon, pead, react, beat4 := EarningsColumns(dates, c, vol, in)
	if !math.IsNaN(soon[50]) {
		t.Fatal("features must be NaN before coverage + warm-up")
	}
	if soon[299] != 1 || soon[270] != 0 || soon[290] <= 0 {
		t.Fatalf("earn_soon wrong: %v %v %v", soon[270], soon[290], soon[299])
	}
	if pead[300] <= 0.39 || react[300] <= 0.9 || pead[299] != 0 {
		t.Fatalf("post-earnings features wrong: pead=%v react=%v before=%v", pead[300], react[300], pead[299])
	}
	if beat4[300] != 1 {
		t.Fatalf("one known beat => streak +1, got %v", beat4[300])
	}
	if pead[330] >= pead[301] {
		t.Fatal("post-earnings features must decay")
	}
	b0, r, ok := ReactionBars(dates, in.Events[1])
	if !ok || b0 != 380 || r != 381 {
		t.Fatalf("after-hours reaction bars wrong: %d %d", b0, r)
	}
}

// A report due after today's close is one bar away: the input must read as it
// did on every such day in the training history, not as "no report".
func TestEarnSoonOnReportDay(t *testing.T) {
	var dates []string
	for d := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC); len(dates) < 300; d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			dates = append(dates, d.Format("2006-01-02"))
		}
	}
	c, vol := make([]float64, 300), make([]float64, 300)
	for i := range c {
		c[i], vol[i] = 100, 0.01
	}
	in := &EarningsInput{CoveredFrom: dates[0], Events: []EarningsEvent{{Date: dates[250], Time: "after", Surprise: 40}}}
	past, _, _, _ := EarningsColumns(dates, c, vol, in)
	live, pead, _, _ := EarningsColumns(dates[:251], c[:251], vol[:251], in)
	if past[250] != 1 || live[250] != 1 {
		t.Errorf("earn_soon on the report day: history %v, live %v; want 1 and 1", past[250], live[250])
	}
	if pead[250] != 0 {
		t.Errorf("surprise used before the price could react: %v", pead[250])
	}
}

func dailySeries(n int, meta market.Meta) *market.Series {
	s := &market.Series{Meta: meta}
	d := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range n {
		c := 100 + float64(i%17) + float64(i)/10
		s.Bars = append(s.Bars, market.Bar{Date: d.Format("2006-01-02"), Open: c, High: c + 1, Low: c - 1, Close: c, Volume: 1000})
		d = d.AddDate(0, 0, 1)
	}
	return s
}

// The cached UTC offset is whatever it was on download day. Two New York
// series cached in different seasons must still line up on the same day.
func TestNoLagWithinOneTimezone(t *testing.T) {
	asset := dailySeries(400, market.Meta{Symbol: "A", Class: market.ClassEquity, Timezone: "America/New_York", GMTOffset: -14400})
	bench := dailySeries(400, market.Meta{Symbol: "^GSPC", Class: market.ClassIndex, Timezone: "America/New_York", GMTOffset: -18000})
	m := Build(Inputs{Asset: asset, Benchmark: bench})
	if got, want := m.Raw["bench_close"][399], bench.Bars[399].Close; got != want {
		t.Errorf("benchmark close %v is not the same day's %v", got, want)
	}
	// Tokyo closes before New York opens: still lagged.
	asset.Meta.Timezone, asset.Meta.GMTOffset = "Asia/Tokyo", 32400
	m = Build(Inputs{Asset: asset, Benchmark: bench})
	if got, want := m.Raw["bench_close"][399], bench.Bars[398].Close; got != want {
		t.Errorf("Tokyo row sees New York close %v, want the previous day's %v", got, want)
	}
}

// Crypto trades every day, so its week, month and year are 7, 30 and 365 bars.
func TestCryptoWindows(t *testing.T) {
	s := dailySeries(500, market.Meta{Symbol: "X-USD", Class: market.ClassCrypto})
	s.Bars[499-300].High = 1000 // 300 days ago
	if got := Build(Inputs{Asset: s}).Raw["hi52"][499]; got != 1000 {
		t.Errorf("52-week high = %v, missed the high of 300 days ago", got)
	}
	for class, want := range map[market.AssetClass][4]int{market.ClassCrypto: {7, 30, 90, 365}, market.ClassEquity: {5, 21, 63, 252}} {
		s := dailySeries(500, market.Meta{Symbol: "X", Class: class})
		m := Build(Inputs{Asset: s})
		since := func(bars int) float64 { return math.Log(s.Bars[499].Close / s.Bars[499-bars].Close) }
		expect := map[string]float64{"ret_5": since(want[0]), "ret_21": since(want[1]), "ret_63": since(want[2]), "mom_12_1": since(want[3]) - since(want[1])}
		for key, w := range expect {
			if v := m.All[key][499]; math.Abs(v-w) > 1e-12 {
				t.Errorf("%s %s = %v, want %v", class, key, v, w)
			}
		}
	}
}

// Rows of a full history and of one cut at that row must be identical, with
// every kind of input present: this is what makes a replay honest.
func TestTruncationInvariance(t *testing.T) {
	full := dailySeries(900, market.Meta{Symbol: "X-USD", Class: market.ClassCrypto})
	daily := map[string]float64{}
	for i, b := range full.Bars {
		daily[b.Date] = float64(i % 90)
	}
	macro := map[string]*market.Series{}
	for i, sym := range []string{"^VIX", "^TNX", "DX-Y.NYB", "^VIX3M", "^SKEW", "^VVIX"} {
		m := dailySeries(900, market.Meta{Symbol: sym, Class: market.ClassIndex})
		for j := range m.Bars {
			m.Bars[j].Close += math.Sin(float64(j*(i+2))) * 5
		}
		macro[sym] = m
	}
	in := Inputs{Asset: full, Benchmark: macro["^VIX"], Macro: macro, FearGreed: daily, Funding: daily,
		Earnings: &EarningsInput{CoveredFrom: full.Bars[0].Date, Events: []EarningsEvent{{Date: full.Bars[600].Date, Time: "after", Surprise: 10}}}}
	whole := Build(in)
	for _, cut := range []int{600, 601, 750} {
		short := *full
		short.Bars = full.Bars[:cut+1]
		in.Asset = &short
		part := Build(in)
		for key, col := range part.All {
			a, b := col[cut], whole.All[key][cut]
			if a != b && !(math.IsNaN(a) && math.IsNaN(b)) {
				t.Errorf("%s at row %d: %v when cut there, %v with later data", key, cut, a, b)
			}
		}
	}
}
