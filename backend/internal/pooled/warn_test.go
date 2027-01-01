package pooled

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/market"
)

// madeUp is a price history whose swings come in spells (or don't).
func madeUp(seed uint64, from string, n int, spells bool) []market.Bar {
	rng := rand.New(rand.NewPCG(seed, 1))
	d, _ := time.Parse(time.DateOnly, from)
	c, lv := 100.0, 0.0
	out := make([]market.Bar, 0, n)
	for len(out) < n {
		d = d.AddDate(0, 0, 1)
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue
		}
		if spells {
			lv = 0.97*lv + 0.2*rng.NormFloat64()
		}
		o := c
		c *= math.Exp(0.01 * math.Exp(lv) * rng.NormFloat64())
		out = append(out, market.Bar{Date: d.Format(time.DateOnly), Open: o, High: math.Max(o, c) * 1.001, Low: math.Min(o, c) * 0.999, Close: c})
	}
	return out
}

func madeUpPool(assets int, spells bool) (ins []WarnInput) {
	for i := range assets {
		ins = append(ins, WarnInput{Meta: market.Meta{Symbol: fmt.Sprint("A", i), Class: market.ClassEquity}, Bars: madeUp(uint64(i), "2016-01-01", 2600, spells)})
	}
	return ins
}

func TestTrainWarnFindsSpellsAndNothingInNoise(t *testing.T) {
	h := market.Horizon{Key: "1d", Bars: 1}
	noise, err := TrainWarn(context.Background(), PoolEquity, h, madeUpPool(12, false), nil)
	if err != nil {
		t.Fatal(err)
	}
	if noise.Shipped() {
		t.Errorf("warnings in pure noise: %+v", noise.Record)
	}
	if r := noise.Record; math.Abs(r.Normal-0.2) > 0.03 || math.Abs(r.NormalUsual-0.5) > 0.03 || r.From < "2023-01-01" || r.Assets != 12 {
		t.Errorf("the usual shares are off: %+v", r)
	}
	ins := madeUpPool(12, true)
	// Shares the model never learns from, where big moves come without warning.
	outside := madeUpPool(6, false)
	for i := range outside {
		outside[i].Meta.Symbol, outside[i].Meta.Class = fmt.Sprintf("OUT%d", i), market.ClassEquity
		for k := range outside[i].Bars {
			outside[i].Bars[k].Volume = 1e9
		}
	}
	m, err := TrainWarn(context.Background(), PoolEquity, h, ins, outside)
	if err != nil {
		t.Fatal(err)
	}
	r := m.Record
	if r.Rivals[0].P > 0.001 || r.Follows < r.Normal+0.1 || r.FollowsUsual < r.NormalUsual+0.05 {
		t.Errorf("missed the spells: %+v", r)
	}

	if f, ok := m.Forecast(ins[0]); !ok || f.Record != &m.Record {
		t.Error("no forecast from a full history, or not with the pool's own record")
	}
	// The pool's record was quoted for every share, and was too good for the rest.
	o := m.Outside
	if o == nil || o.Assets != 6 || o.From < warnTestFrom || o.Follows >= r.Follows-0.05 {
		t.Fatalf("the record of other shares: %+v; the pool's: %+v", o, r)
	}
	for _, b := range o.Bands {
		if !b.Outside {
			t.Errorf("a band that doesn't say whose it is: %+v", b)
		}
	}
	if f, ok := m.Forecast(outside[0]); !ok || f.Record != o {
		t.Error("another share isn't given the record of such shares")
	}
	for symbol, class := range map[string]market.AssetClass{"FUND": market.ClassETF, "OUT0": market.ClassEquity} {
		if _, like := m.RecordFor(market.Meta{Symbol: symbol, Class: class}); like != (class == market.ClassEquity) {
			t.Errorf("%s: a record to quote %v; no fund outside the pool was tested", symbol, like)
		}
	}
	// Futures often have a settlement and no trades on record. It is a real
	// price, and its move is a real move.
	settled, last := ins[0], ins[0].Bars[len(ins[0].Bars)-1].Close*1.09
	next := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
	settled.Bars = append(slices.Clone(settled.Bars), market.Bar{Date: next, Open: last, High: last, Low: last, Close: last})
	before, _ := m.Forecast(ins[0])
	if f, ok := m.Forecast(settled); !ok || f.P <= before.P {
		t.Errorf("a 9%% settlement move was left out: %+v, was %+v", f, before)
	}

	// A pool that failed the 2026 test stays out however well it does later.
	m.Pool, m.Horizon = PoolCrypto, "1w"
	for i := range m.Record.Rivals {
		m.Record.Rivals[i] = WarnRival{Gain: 0.1, P: 0}
	}
	if m.Shipped() {
		t.Error("a pool that failed its test may not warn")
	}
	m.Horizon = "1d"
	if !m.Shipped() {
		t.Error("a pool that passed and still beats its rivals should warn")
	}
	m.Record.Rivals[2].P = 0.03
	if m.Shipped() {
		t.Error("no longer clearly better than the simple rule: it may not warn")
	}
}

// What is known on a day must not depend on anything after it.
func TestWarnInputsDontSeeTheFuture(t *testing.T) {
	bars := madeUp(7, "2018-01-01", 900, true)
	mkt := map[string]*market.Series{}
	for i, s := range WarnSymbols {
		mkt[s] = &market.Series{Meta: market.Meta{Symbol: s, Class: market.ClassIndex}, Bars: madeUp(uint64(50+i), "2018-01-01", 900, true)}
	}
	reports := []string{bars[300].Date, bars[363].Date, bars[426].Date, bars[489].Date, bars[552].Date, bars[615].Date, bars[678].Date, bars[702].Date, bars[760].Date}
	for _, h := range []int{1, 5, 21} {
		full := buildWarnTable(WarnInput{Meta: market.Meta{Symbol: "A", Class: market.ClassEquity}, Bars: bars, Reports: reports, Market: mkt}, h, "")
		for _, at := range []int{640, 700, 701, 702, 759} {
			later := slices.Clone(bars)
			for i := at + 1; i < len(later); i++ {
				later[i].Open, later[i].High, later[i].Low, later[i].Close = 5, 50, 1, 7
			}
			lateMkt := map[string]*market.Series{}
			for s, x := range mkt {
				c := *x
				c.Bars = slices.Clone(x.Bars)
				for i := range c.Bars {
					if c.Bars[i].Date > bars[at].Date {
						c.Bars[i].Close = 1
					}
				}
				lateMkt[s] = &c
			}
			for name, in := range map[string]WarnInput{
				"changed": {Bars: later, Reports: reports, Market: lateMkt},
				"cut off": {Bars: bars[:at+1], Reports: reports, Market: mkt}, // as it is when forecasting
			} {
				in.Meta = market.Meta{Symbol: "A", Class: market.ClassEquity}
				got := buildWarnTable(in, h, "")
				if !slices.Equal(got.x[at], full.x[at]) || got.limit[at] != full.limit[at] {
					t.Errorf("%d bars ahead, day %d: inputs change when the future is %s\n%v\n%v", h, at, name, got.x[at], full.x[at])
				}
			}
		}
	}
}

func TestReportsDueInAWindow(t *testing.T) {
	var days []string
	for _, b := range madeUp(1, "2020-01-01", 400, false) {
		days = append(days, b.Date)
	}
	ret := make([]float64, len(days))
	var past []string
	for _, i := range []int{60, 120, 180, 240} {
		past = append(past, days[i])
		ret[i+1] = 0.08 // it reports in the evening, so the next day moves
	}
	due := func(ret []float64, past []string, next string, at, h int) bool {
		in, _, _ := newReports(append(slices.Clone(past), next), days, ret).at(at, days[at], days[at+h])
		return in
	}
	for name, c := range map[string]struct {
		ret  []float64
		past []string
		at   int
		want bool
	}{
		"evening reporter, the day before the report":   {ret, past, 299, false},
		"evening reporter, the day of the report":       {ret, past, 300, true},
		"evening reporter, the day after":               {ret, past, 301, false},
		"morning reporter, the day before the report":   {shift(ret), past, 299, true},
		"morning reporter, the day of the report":       {shift(ret), past, 300, false},
		"no history: either, the day before the report": {ret, nil, 299, true},
		"no history: either, the day of the report":     {ret, nil, 300, true},
	} {
		if got := due(c.ret, c.past, days[300], c.at, 1); got != c.want {
			t.Errorf("%s: due = %v, want %v", name, got, c.want)
		}
	}
	if !due(ret, past, days[300], 296, 5) || due(ret, past, days[300], 295, 5) {
		t.Error("a week ahead: the report moves the price on the day after it")
	}
	if _, size, since := newReports(past, days, ret).at(243, days[243], days[244]); size != 0.08 || since != 3 {
		t.Errorf("size %v since %v, want 0.08 and 3", size, since)
	}
}

func shift(x []float64) []float64 { return append(slices.Clone(x[1:]), 0) }

func TestWarnModelCovers(t *testing.T) {
	coins := &WarnModel{Pool: PoolCrypto, Assets: []string{"BTC-USD"}}
	shares := &WarnModel{Pool: PoolEquity, Assets: []string{"AAPL"}}
	metals := &WarnModel{Pool: PoolCommodities, Assets: []string{"GC=F"}}
	trades := func(price, volume float64) (out []market.Bar) {
		for range 70 {
			out = append(out, market.Bar{Close: price, Volume: volume})
		}
		return out
	}
	big := trades(50, 1e6)
	for _, c := range []struct {
		m      *WarnModel
		symbol string
		class  market.AssetClass
		bars   []market.Bar
		why    string // "" when it is covered
	}{
		{coins, "BTC-USD", market.ClassCrypto, nil, ""},
		{coins, "WIF-USD", market.ClassCrypto, big, "tested on 1 large coins"},
		{shares, "GE", market.ClassEquity, big, ""},
		{shares, "AAPL", market.ClassEquity, trades(3, 10), ""}, // tested itself
		{shares, "VOD.L", market.ClassEquity, big, "US-listed"},
		{shares, "XRX", market.ClassEquity, trades(1.2, 1e8), "under $5"},
		{shares, "TINY", market.ClassEquity, trades(50, 1e5), "trades too little"},
		{shares, "NEW", market.ClassEquity, nil, "trades too little"},
		{shares, "^GSPC", market.ClassIndex, big, "not on indices"},
		{metals, "GC=F", market.ClassFuture, nil, ""},
		{metals, "ZC=F", market.ClassFuture, big, "this commodity"},
	} {
		ok, why := c.m.Covers(market.Meta{Symbol: c.symbol, Class: c.class}, c.bars)
		if ok != (c.why == "") || !strings.Contains(why, c.why) {
			t.Errorf("%s: %v, %q", c.symbol, ok, why)
		}
	}
	// One busy day doesn't make a share heavily traded.
	quiet := trades(50, 1e5)
	quiet[69].Volume = 1e9
	if ok, _ := shares.Covers(market.Meta{Symbol: "TINY", Class: market.ClassEquity}, quiet); ok {
		t.Error("one busy day counted for the whole three months")
	}
}

// warnings makes n warnings of chance p on each of the given months, of which
// the share `true` comes true.
func warnings(rows *[]row, p *[]float64, chance float64, months, each int, comes float64, report bool) {
	for m := range months {
		for k := range each {
			r := row{date: time.Date(2023, time.Month(1+m), 3, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), x: make([]float64, len(warnKeys))}
			r.labelEnd = r.date
			if float64(k) < comes*float64(each) {
				r.y = 1
			}
			if report {
				r.x[reportInput] = 1
			}
			*rows, *p = append(*rows, r), append(*p, chance)
		}
	}
}

// One average for every warning told people that a 31% chance comes true as
// often as a 60% one.
func TestWarningsAreQuotedByStrength(t *testing.T) {
	var rows []row
	var p []float64
	ids := func() (out []int) {
		for i := range rows {
			out = append(out, i)
		}
		return out
	}
	warnings(&rows, &p, 0.32, 40, 20, 0.30, false)
	warnings(&rows, &p, 0.37, 40, 20, 0.35, false)
	warnings(&rows, &p, 0.45, 40, 20, 0.45, false)
	warnings(&rows, &p, 0.60, 40, 20, 0.60, false)
	warnings(&rows, &p, 0.20, 40, 20, 0.90, false) // not warnings: never counted
	rec := &WarnRecord{Bands: warnBandsOf(rows, ids(), p)}
	for chance, want := range map[float64]float64{0.30: 0.30, 0.349: 0.30, 0.35: 0.35, 0.45: 0.45, 0.99: 0.60} {
		if b := rec.Like(chance, true); b == nil || math.Abs(b.Follows-want) > 1e-9 || b.Report != nil {
			t.Errorf("%.3f: %+v, want %v", chance, b, want)
		}
	}
	if rec.Like(0.299, false) != nil {
		t.Error("29.9% isn't a warning")
	}

	// With a report due they are kept apart, once there are enough of both. Too
	// few of one strength, or all from a few months, join the next.
	warnings(&rows, &p, 0.32, 40, 20, 0.40, true)
	warnings(&rows, &p, 0.37, 5, 100, 0.90, true)
	warnings(&rows, &p, 0.55, 40, 2, 0.50, true)
	rec.Bands = warnBandsOf(rows, ids(), p)
	if b := rec.Like(0.32, true); b == nil || b.Report == nil || !*b.Report || math.Abs(b.Follows-0.40) > 1e-9 {
		t.Errorf("with a report due: %+v", b)
	}
	if b := rec.Like(0.32, false); b == nil || b.Report == nil || *b.Report || math.Abs(b.Follows-0.30) > 1e-9 {
		t.Errorf("without one: %+v", b)
	}
	if b := rec.Like(0.36, true); b == nil || b.From != 0.35 || b.To != 1 || b.N != 580 || b.Periods < minBandPeriods {
		t.Errorf("thin strengths weren't joined: %+v", b)
	}
}

func TestWarnPeriodsShareNoDay(t *testing.T) {
	var rows []row
	for _, d := range [][2]string{{"2023-01-02", "2023-02-15"}, {"2023-02-10", "2023-03-15"}, {"2023-02-15", "2023-03-20"}, {"2023-02-20", "2023-03-22"}} {
		rows = append(rows, row{date: d[0], labelEnd: d[1]})
	}
	if n := warnPeriods(rows, []int{3, 0, 2, 1}); n != 2 {
		t.Errorf("%d periods, want 2", n)
	}
}

// The test may only use report dates that could have been guessed beforehand.
func TestGuessedReports(t *testing.T) {
	real := []string{"2024-01-24", "2024-04-24", "2024-07-24", "2025-01-29", "2025-04-23", "2025-12-01"}
	want := []string{"2025-01-22", "2025-04-23"} // a year on from the two of early 2024, same weekday
	if got := guessedReports(real); !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if warnKeys[reportInput] != "report" {
		t.Errorf("reportInput points at %q", warnKeys[reportInput])
	}
	bars := madeUp(3, "2022-01-01", 900, false)
	day := bars[700].Date
	in := WarnInput{Meta: market.Meta{Symbol: "A", Class: market.ClassEquity}, Bars: bars, Reports: []string{day}}
	known := buildWarnTable(in, 5, "")
	in.Ahead = guessedReports(in.Reports)
	blind := buildWarnTable(in, 5, "")
	if known.x[697][reportInput] != 1 || blind.x[697][reportInput] != 0 {
		t.Error("a report nobody could have guessed was seen coming")
	}
	if !slices.Equal(known.x[702], blind.x[702]) {
		t.Error("once out, a report is known either way")
	}
}

func TestAddBars(t *testing.T) {
	days := []string{"2026-12-30", "2026-12-31"} // a Wednesday and a Thursday
	if got := addBars(days, 0, 1, market.US); got != "2026-12-31" {
		t.Error(got)
	}
	if got := addBars(days, 1, 5, market.US); got != "2027-01-08" { // New Year's Day is a holiday
		t.Error(got)
	}
	if got := addBars(days, 1, 5, market.VenueOf("BTC-USD", market.ClassCrypto)); got != "2027-01-05" {
		t.Error(got)
	}
}

func TestDayVariance(t *testing.T) {
	// A day that swings widely but ends where it began isn't calm.
	if v := dayVariance(market.Bar{Open: 100, High: 105, Low: 95, Close: 100}, 0, 0); math.Sqrt(v) < 0.05 {
		t.Errorf("swing = %v", math.Sqrt(v))
	}
	// A provider that gives only closes.
	if v := dayVariance(market.Bar{Open: 100, High: 100, Low: 100, Close: 100}, 0, 0.02); v != 0.0004 {
		t.Errorf("v = %v", v)
	}
}
