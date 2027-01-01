package pooled

import (
	"math"
	"sort"
	"time"

	"github.com/sodiq/financial-market/backend/internal/features"
	"github.com/sodiq/financial-market/backend/internal/market"
)

// The inputs of the big-move warnings: how rough an asset has been lately and
// what is scheduled, all as known at the close of the day.

// WarnInput is what one asset's inputs are read from.
type WarnInput struct {
	Meta    market.Meta
	Bars    []market.Bar
	Reports []string                  // earnings dates, past and scheduled, oldest first
	Ahead   []string                  // the dates to look ahead at, when they aren't Reports: see guessedReports
	Market  map[string]*market.Series // see WarnSymbols; missing ones read as "nothing unusual"
}

// WarnSymbols are the market-wide series the inputs use.
var WarnSymbols = []string{"^VIX", "^VIX9D", "^VIX3M", "^VXN", "^OVX", "^GVZ", "^GSPC", "BTC-USD"}

// impliedFor is the options-market index that prices an asset's own kind of
// risk; the rest use the VIX.
var impliedFor = map[string]string{
	"CL=F": "^OVX", "USO": "^OVX", "GC=F": "^GVZ", "GLD": "^GVZ", "SI=F": "^GVZ", "SLV": "^GVZ",
	"QQQ": "^VXN", "XLK": "^VXN", "SMH": "^VXN", "ARKK": "^VXN",
}

// warnKeys names the inputs, in the order a model's weights are in. All but the
// yes-or-no ones are logs of a ratio to the asset's own past year.
var warnKeys = []string{
	"limit",                            // the move that counts as big, against the year's swings
	"week", "month", "quarter", "last", // swings in closing prices, and the latest day's
	"range1", "range5", "range21", "gap", // the same from each day's high, low and open, and the overnight jump
	"implied", "implied5", "slope9", "slope3m", // what option prices expect: level, week's change, 9 days and a month against longer
	"market5", "market21", // swings in the S&P 500, or bitcoin for coins
	"report", "reportsize", "reported", // earnings due inside the window, their usual size, and just published
	"mon", "tue", "wed", "thu", "fri", "sat", "sun", // a day ahead only
}

const (
	limitInput = 0 // "limit" and "month" are also models of their own, to beat: see TrainWarn
	monthInput = 2

	reportInput = 15 // "report"

	// bigMove is the share of the past year's moves that a "big" one exceeds.
	bigMove = 0.80
)

// warnTable holds one asset's inputs for one horizon, by bar.
type warnTable struct {
	dates []string
	lc    []float64
	limit []float64   // the move that counts as big (absolute log return)
	usual []float64   // the middle move
	x     [][]float64 // by warnKeys; nil when the history is too short or broken
}

// buildWarnTable reads the inputs at every bar from `from` on, using only that
// bar and earlier ones.
func buildWarnTable(in WarnInput, h int, from string) *warnTable {
	n := len(in.Bars)
	year := int(market.BarsPerYear(in.Meta.Class))
	t := &warnTable{dates: make([]string, n), lc: make([]float64, n), limit: make([]float64, n), usual: make([]float64, n), x: make([][]float64, n)}
	ret, sq, day, gap := make([]float64, n), make([]float64, n+1), make([]float64, n+1), make([]float64, n)
	for i, b := range in.Bars {
		t.dates[i], t.lc[i] = b.Date, math.Log(b.Close)
		r := 0.0
		if i > 0 {
			r = finite(t.lc[i] - t.lc[i-1])
			gap[i] = finite(math.Log(b.Open) - t.lc[i-1])
		}
		ret[i] = r
		sq[i+1], day[i+1] = sq[i]+r*r, day[i]+dayVariance(b, gap[i], r)
	}
	swing := func(sum []float64, i, w int) float64 { return math.Sqrt((sum[i+1]-sum[i+1-w])/float64(w)) + 1e-9 }

	// Outside series, aligned to the asset's days.
	aligned := func(sym string) []float64 {
		s := in.Market[sym]
		if s == nil || len(s.Bars) == 0 {
			return nil
		}
		out := features.Align(t.dates, s, features.Lag(in.Meta, s.Meta))
		for i := range out {
			out[i] = math.Log(out[i])
		}
		return out
	}
	vix, near, far := aligned("^VIX"), aligned("^VIX9D"), aligned("^VIX3M")
	implied := vix
	if own := impliedFor[in.Meta.Symbol]; own != "" {
		if s := aligned(own); s != nil {
			implied = s
		}
	}
	impliedMean := trailingMean(implied, year)
	leader := "^GSPC"
	if in.Meta.Class == market.ClassCrypto {
		leader = "BTC-USD"
	}
	var lead5, lead21 []float64
	if s := in.Market[leader]; s != nil {
		a, b := leaderSwings(s, 5), leaderSwings(s, 21)
		lag := features.Lag(in.Meta, s.Meta)
		lead5, lead21 = features.Align(t.dates, a, lag), features.Align(t.dates, b, lag)
	}
	rep := newReports(in.Reports, t.dates, ret)
	if in.Ahead != nil {
		rep.ahead = in.Ahead
	}

	venue := market.VenueOf(in.Meta.Symbol, in.Meta.Class)
	win := newWindow(year)
	for i := 0; i < n; i++ {
		if i >= h {
			win.push(math.Abs(t.lc[i] - t.lc[i-h]))
		}
		if i < year+h || t.dates[i] < from {
			continue
		}
		lim := win.quantile(bigMove)
		y := swing(sq, i, year)
		if !(lim > 0) || math.IsInf(lim, 0) || !(y > 1e-8) {
			continue
		}
		yr := swing(day, i, year)
		x := map[string]float64{
			"limit": math.Log(lim / (y * math.Sqrt(float64(h)))),
			"week":  math.Log(swing(sq, i, 5) / y), "month": math.Log(swing(sq, i, 21) / y), "quarter": math.Log(swing(sq, i, 63) / y),
			"last":   math.Log(math.Abs(ret[i])/y + 0.05),
			"range1": math.Log(swing(day, i, 1)/yr + 0.05), "range5": math.Log(swing(day, i, 5) / yr), "range21": math.Log(swing(day, i, 21) / yr),
			"gap": math.Log(math.Abs(gap[i])/y + 0.05),
		}
		at := func(s []float64, j int) float64 {
			if j < 0 || j >= len(s) {
				return math.NaN()
			}
			return s[j]
		}
		x["implied"] = at(implied, i) - at(impliedMean, i)
		x["implied5"] = at(implied, i) - at(implied, i-5)
		x["slope9"] = at(near, i) - at(vix, i)
		x["slope3m"] = at(vix, i) - at(far, i)
		x["market5"], x["market21"] = at(lead5, i), at(lead21, i)
		end := addBars(t.dates, i, h, venue)
		due, size, since := rep.at(i, t.dates[i], end)
		if due {
			x["report"] = 1
			x["reportsize"] = math.Log1p(size / (y * math.Sqrt(float64(h))))
		}
		if since <= 5 {
			x["reported"] = 1
		}
		if h == 1 {
			x[weekdayKeys[weekday(t.dates[i])]] = 1
		}
		row := make([]float64, len(warnKeys))
		for j, k := range warnKeys {
			v := x[k]
			if math.IsNaN(v) || math.IsInf(v, 0) {
				v = 0 // before the series began: nothing unusual
			}
			row[j] = math.Max(-zClip, math.Min(zClip, v))
		}
		t.limit[i], t.usual[i], t.x[i] = lim, win.quantile(0.5), row
	}
	return t
}

var weekdayKeys = [7]string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

func weekday(d string) time.Weekday {
	t, _ := time.Parse(time.DateOnly, d)
	return t.Weekday()
}

func finite(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	return x
}

// dayVariance estimates a day's variance from its open, high, low and close
// (Garman and Klass, 1980) plus the overnight gap. It sees swings that end the
// day where they began. Bars without a range fall back to the day's change.
func dayVariance(b market.Bar, gap, r float64) float64 {
	hi, lo := math.Max(b.High, math.Max(b.Open, b.Close)), math.Min(b.Low, math.Min(b.Open, b.Close))
	if !(lo > 0) || !(hi > lo) {
		return r * r
	}
	hl, co := math.Log(hi/lo), math.Log(b.Close/b.Open)
	return gap*gap + 0.5*hl*hl - (2*math.Ln2-1)*co*co
}

// leaderSwings is a series' recent swings against its year's.
func leaderSwings(s *market.Series, w int) *market.Series {
	year := int(market.BarsPerYear(s.Meta.Class))
	out := &market.Series{Meta: s.Meta}
	sum := make([]float64, len(s.Bars)+1)
	for i, b := range s.Bars {
		r := 0.0
		if i > 0 {
			r = finite(math.Log(b.Close / s.Bars[i-1].Close))
		}
		sum[i+1] = sum[i] + r*r
		if i >= year {
			v := 0.5 * math.Log(((sum[i+1]-sum[i+1-w])/float64(w)+1e-12)/((sum[i+1]-sum[i+1-year])/float64(year)+1e-12))
			out.Bars = append(out.Bars, market.Bar{Date: b.Date, Close: v})
		}
	}
	return out
}

func trailingMean(x []float64, w int) []float64 {
	out := make([]float64, len(x))
	sum, cnt := 0.0, 0
	for i, v := range x {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			sum += v
			cnt++
		}
		if i >= w {
			if o := x[i-w]; !math.IsNaN(o) && !math.IsInf(o, 0) {
				sum -= o
				cnt--
			}
		}
		out[i] = math.NaN()
		if cnt >= w/2 {
			out[i] = sum / float64(cnt)
		}
	}
	return out
}

// addBars is the date h bars after bar i: the real one when it has happened,
// else counted in the venue's trading days.
func addBars(dates []string, i, h int, venue market.Venue) string {
	if i+h < len(dates) {
		return dates[i+h]
	}
	return venue.After(dates[len(dates)-1], i+h-(len(dates)-1), time.Time{})
}

// reports answers, for any day, whether an earnings report will move the price
// within a window, and by how much its reports usually do.
//
// The calendar's history has dates but not the time of day, so a report may
// move the price that day or the next. Which one is read off the company's own
// past reports: most always report at the same time of day.
type reports struct {
	dates []string
	ahead []string // dates still to come are read from here
	bar   []int    // first bar on or after the date
	n     int
	ret   []float64
}

func newReports(dates, days []string, ret []float64) *reports {
	r := &reports{dates: dates, ahead: dates, n: len(days), ret: ret}
	for _, d := range dates {
		r.bar = append(r.bar, sort.SearchStrings(days, d))
	}
	return r
}

// at looks at the window that starts after bar i (day today) and ends on day
// end. since is the number of bars since the last report that has been out for
// at least a full day.
func (r *reports) at(i int, today, end string) (in bool, size float64, since int) {
	since = 1 << 30
	k := sort.SearchStrings(r.dates, today) // reports before k are in the past
	same, next, cnt := 0.0, 0.0, 0
	for j := k - 1; j >= 0 && cnt < 8; j-- {
		b := r.bar[j]
		if b+1 > i {
			continue
		}
		if since == 1<<30 {
			since = i - b
		}
		same, next, cnt = same+math.Abs(r.ret[b]), next+math.Abs(r.ret[b+1]), cnt+1
	}
	early, late := true, true // moves the price that day, or the next
	if cnt >= 4 {
		early, late = same >= next, next > same
	}
	for j := sort.SearchStrings(r.ahead, today); j < len(r.ahead) && r.ahead[j] <= end; j++ {
		d := r.ahead[j]
		if early && d > today || late && d < end {
			in = true
		}
	}
	if cnt > 0 {
		size = math.Max(same, next) / float64(cnt)
	}
	return in, size, since
}

// guessedReports are the dates somebody could have expected a year before: each
// report's day a year earlier, on the same weekday. The calendar keeps only the
// final dates, not when they were announced, so a test that reads those knows a
// little too much. A report without one the year before is missing here.
func guessedReports(dates []string) []string {
	out := []string{}
	for _, d := range dates {
		want := addDaysStr(d, -364)
		best, gap := "", 31.0
		for i := sort.SearchStrings(dates, addDaysStr(want, -30)); i < len(dates); i++ {
			g := math.Abs(daysApart(want, dates[i]))
			if g >= gap {
				break // they are in order, so the rest are further away still
			}
			best, gap = dates[i], g
		}
		if best != "" {
			out = append(out, addDaysStr(best, 364))
		}
	}
	sort.Strings(out)
	return out
}

func daysApart(a, b string) float64 {
	x, _ := time.Parse(time.DateOnly, a)
	y, _ := time.Parse(time.DateOnly, b)
	return y.Sub(x).Hours() / 24
}

// window is the last n values, kept sorted.
type window struct {
	n      int
	order  []float64
	sorted []float64
}

func newWindow(n int) *window { return &window{n: n} }

func (w *window) push(v float64) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0 // a broken price: no move
	}
	if len(w.order) == w.n {
		i := sort.SearchFloat64s(w.sorted, w.order[0])
		w.sorted = append(w.sorted[:i], w.sorted[i+1:]...)
		w.order = w.order[1:]
	}
	w.order = append(w.order, v)
	i := sort.SearchFloat64s(w.sorted, v)
	w.sorted = append(w.sorted, 0)
	copy(w.sorted[i+1:], w.sorted[i:])
	w.sorted[i] = v
}

func (w *window) quantile(q float64) float64 {
	if len(w.sorted) < w.n {
		return math.NaN()
	}
	pos := q * float64(len(w.sorted)-1)
	lo := int(pos)
	hi := min(lo+1, len(w.sorted)-1)
	return w.sorted[lo] + (pos-float64(lo))*(w.sorted[hi]-w.sorted[lo])
}
