package vol

import (
	"math"
	"sort"
)

// Rules are the choices a price range is made by. They were picked once, for
// every asset, on forecasts made before 2022 and checked on later ones (see
// cmd/rangecheck and DECISIONS.md), never per asset: a choice made on the same
// record that is then quoted would flatter it.
type Rules struct {
	HAR     bool // scale by the HAR volatility forecast, else by the last 63 bars
	Online  bool // move each edge outwards after misses and inwards after holds
	Reports bool // widen for an earnings report inside the horizon
	Extra   bool // count a report's jump for more than past ones averaged, see reportExtra
}

// InUse are the rules behind every range the app shows.
var InUse = Rules{HAR: true, Online: true, Reports: true, Extra: true}

const (
	rangeYears   = 10   // the record quoted covers this many recent years...
	rangePeriods = 40   // ...or as far back as this many separate periods need
	onlineStep   = 0.01 // how far an edge's tail share moves per separate period
	minReactions = 4    // past reports needed to size the next one
)

// tails are the shares of outcomes below each percentile given.
var tails = map[string]float64{"p05": 0.05, "p10": 0.10, "p25": 0.25, "p50": 0.50, "p75": 0.75, "p90": 0.90, "p95": 0.95}

// Bars are one asset's daily prices, oldest first.
type Bars struct {
	Dates                  []string
	Open, High, Low, Close []float64
}

// Reaction is the price reaction to an earnings report: from the close of bar
// Before to the close of bar After. After lies past the last bar when the
// price hasn't reacted yet.
type Reaction struct{ Before, After int }

// Range is the range of returns to expect over one horizon, and its record:
// how the same steps did on every earlier day, each time knowing only what was
// known then.
type Range struct {
	Quantiles map[string]float64 // log returns by percentile, p05 to p95
	Mean      float64            // average simple return
	Gain      float64            // average gain of the outcomes that rose
	Loss      float64            // average loss of those that didn't, as a positive number
	Sigma     float64            // expected σ of the log return, with any report
	Outlook   Outlook
	Widened   float64 // what a report inside the horizon widened it by; 1 is not at all
	Warned    float64 // what a warning of a big move widened it by; 1 is not at all
	Record    Record  // all days
	Reports   *Record // only days with a report inside the horizon, when today is one
	past      sample  // the outcomes it was read from, each divided by the σ expected at the time
}

// Outlook is the volatility the range is scaled to, and how well such
// forecasts did on the days of the record.
type Outlook struct {
	Daily        float64 `json:"daily"`        // expected σ of a day's log return over the horizon, without a report's jump
	NaiveDaily   float64 `json:"naiveDaily"`   // the same over the last 63 bars
	LongRunDaily float64 `json:"longRunDaily"` // and over the whole history
	Loss         float64 `json:"loss"`         // average QLIKE loss of the forecast in testing; lower is better
	NaiveLoss    float64 `json:"naiveLoss"`    // and of using the last 63 bars instead
}

// Record is how often the 80% range held in testing.
type Record struct {
	N        int     `json:"n"`        // days tested
	Separate int     `json:"separate"` // of them, stretches that don't overlap
	Held     float64 `json:"held"`     // share of outcomes inside
	HeldLow  float64 `json:"heldLow"`  // 95% interval of that share, from the separate stretches
	HeldHigh float64 `json:"heldHigh"`
	Below    float64 `json:"below"` // share that ended below the lower edge
	From     string  `json:"from"`
	To       string  `json:"to"`
	// The price goes past an edge on the way more often than it ends there.
	TouchLow  float64 `json:"touchLow"`
	TouchHigh float64 `json:"touchHigh"`
	// Slipped is the share of the times it touched the lower edge that the day
	// opened already well past it: a stop there would have sold at least a
	// tenth further away than planned.
	Slipped float64 `json:"slipped"`
}

// Day is one step of the walk: the range given on bar T and what followed.
type Day struct {
	T      int
	Lo, Hi float64 // 10th and 90th percentiles, as log returns
	Report bool    // one falls inside the horizon
	Known  bool    // the horizon is over
	Return float64
}

// RangeFor walks through the asset's history one bar at a time. On each it
// gives a range from every outcome known by then, scaled to the volatility
// expected from there, and later scores it. The range for the last bar is
// simply the walk's last step, so the record is about the very thing shown.
// It returns nil when the history is too short.
func RangeFor(b Bars, h, barsPerYear int, reacts []Reaction, rules Rules) *Range {
	r, _ := walk(b, h, barsPerYear, reacts, rules)
	return r
}

// Walk is RangeFor with every step, for checking the rules.
func Walk(b Bars, h, barsPerYear int, reacts []Reaction, rules Rules) (*Range, []Day) {
	return walk(b, h, barsPerYear, reacts, rules)
}

func walk(b Bars, h, barsPerYear int, reacts []Reaction, rules Rules) (*Range, []Day) {
	s := newSeries(b.Close, windowsFor(barsPerYear))
	first, last := s.win[2]+1, s.n-1
	begin := first + trainYears*barsPerYear + h // the first bar with enough known outcomes behind it
	if h < 1 || begin > last {
		return nil, nil
	}
	inside, jump := reportsAhead(s, reacts, h, rules.Reports && h < barsPerYear)
	extra := 1.0
	if rules.Extra {
		extra = reportExtra
	}
	for t := range jump {
		jump[t] *= extra
	}

	fc := s.train(first, begin-h, h)
	sigma := make([]float64, s.n) // σ of the log return over the horizon, as expected on each bar
	at := func(t int) float64 {
		v := s.naive(t) + eps
		if rules.HAR {
			v = fc.predict(s.x(t))
		}
		v *= float64(h)
		if inside[t] {
			v += jump[t]
		}
		return math.Sqrt(v)
	}
	ret := func(t int) float64 { return s.logp[t+h] - s.logp[t] }
	var past sample // outcomes known so far, each divided by the σ expected at the time
	for t := first; t < begin; t++ {
		sigma[t] = at(t)
		if t <= begin-h {
			past = append(past, ret(t)/sigma[t])
		}
	}
	sort.Float64s(past)

	below, above := 0.10, 0.10 // the tail share aimed at outside each edge
	days := make([]Day, 0, last-begin+1)
	for t := begin; t <= last; t++ {
		if t > begin {
			if (t-begin)%(barsPerYear/4) == 0 {
				fc = s.train(first, t-h, h)
			}
			past.add(ret(t-h) / sigma[t-h])
		}
		if k := t - h - begin; k >= 0 { // that range is over: score it
			d := &days[k]
			d.Known, d.Return = true, ret(t-h)
			if rules.Online {
				below = nudge(below, d.Return < d.Lo, h)
				above = nudge(above, d.Return > d.Hi, h)
			}
		}
		sigma[t] = at(t)
		n := len(past) / h
		q := func(p float64) float64 { return sigma[t] * past.at(level(shift(p, below, above), n)) }
		days = append(days, Day{T: t, Lo: q(0.10), Hi: q(0.90), Report: inside[t]})
	}

	out := &Range{Quantiles: map[string]float64{}, Sigma: sigma[last], Widened: 1, Warned: 1, past: past}
	n := len(past) / h
	for k, p := range tails {
		out.Quantiles[k] = sigma[last] * past.at(level(shift(p, below, above), n))
	}
	out.Mean, out.Gain, out.Loss = averages(past, sigma[last])
	from := max(begin, last-h-max(rangeYears*barsPerYear, rangePeriods*h)+1)
	out.Record = score(b, days[from-begin:], h, false)
	calm := func(t int) float64 { return (sigma[t]*sigma[t] - jump[t]) / float64(h) }
	out.Outlook = Outlook{Daily: math.Sqrt(calm(last)), NaiveDaily: math.Sqrt(s.naive(last)), LongRunDaily: math.Sqrt(s.rv(0, last))}
	if n := float64(last - h - from + 1); n > 0 {
		for t := from; t <= last-h; t++ {
			was := s.rv(t, t+h) + eps
			out.Outlook.Loss += qlike(was/calm(t)) / n
			out.Outlook.NaiveLoss += qlike(was/(s.naive(t)+eps)) / n
		}
	}
	if inside[last] {
		out.Widened = sigma[last] / math.Sqrt(calm(last)*float64(h))
		if rec := score(b, days, h, true); rec.N > 0 {
			out.Reports = &rec
		}
	}
	return out, days
}

// qlike is the usual loss for variance forecasts, given actual ÷ forecast.
func qlike(ratio float64) float64 { return ratio - math.Log(ratio) - 1 }

// reportsAhead says for each bar whether a report falls inside its horizon,
// and the average squared reaction to the reports before it. It assumes the
// date was known, as it is weeks ahead.
func reportsAhead(s *series, reacts []Reaction, h int, on bool) (inside []bool, jump []float64) {
	inside, jump = make([]bool, s.n), make([]float64, s.n)
	if !on {
		return inside, jump
	}
	rs := append([]Reaction(nil), reacts...)
	sort.Slice(rs, func(i, j int) bool { return rs[i].After < rs[j].After })
	next, n, sum := 0, 0, 0.0
	for t := range s.n {
		for next < len(rs) && rs[next].After <= t {
			x := s.logp[rs[next].After] - s.logp[max(0, rs[next].Before)]
			sum += x * x
			n++
			next++
		}
		if n >= minReactions && next < len(rs) && rs[next].After <= t+h {
			inside[t], jump[t] = true, sum/float64(n)
		}
	}
	return inside, jump
}

// reportExtra is how much more than the average past reaction a report counts
// for. With 1, ranges with a report inside held 73% (a day), 75% (a week) and
// 78% (a month) of the time before 2022. 1.6 is the smallest step of a tenth
// that brought all three to 80% there; later years played no part.
const reportExtra = 1.6

// warnExtra is how much a warning of a big move adds to the variance of a US
// share's or fund's next day, for each unit of its chance above the usual one in
// five. Before December 2022, ranges on warned days without a report held 75% of
// the time; this is the smallest step tried that brought them to 80% there.
// Later days played no part (see cmd/rangecheck).
const warnExtra = 1.4

// WarnStretch is what a warning with chance p multiplies the range by.
func WarnStretch(p float64) float64 { return math.Sqrt(1 + warnExtra*math.Max(0, p-0.20)) }

// Warn widens the range for a warning with chance p, and with it everything read
// off the range. A report inside has widened it already, for the same reason.
func (r *Range) Warn(p float64) {
	if r.Widened > 1 || r.Warned > 1 {
		return
	}
	r.Warned = WarnStretch(p)
	r.Sigma *= r.Warned
	for k := range r.Quantiles {
		r.Quantiles[k] *= r.Warned
	}
	r.Mean, r.Gain, r.Loss = averages(r.past, r.Sigma)
}

// nudge moves the tail share aimed at outside one edge: down after a miss, so
// the edge goes out, and a little up after each hold. In balance it misses one
// time in ten (adaptive conformal inference, Gibbs and Candès 2021).
func nudge(tail float64, missed bool, h int) float64 {
	step := onlineStep / float64(h) // overlapping outcomes repeat each other
	if missed {
		tail -= step * 0.90
	} else {
		tail += step * 0.10
	}
	return math.Max(0.01, math.Min(0.25, tail))
}

// shift turns a percentile into the one to read when the outer tenths have
// been moved to below and above. Percentiles in between move in proportion.
func shift(p, below, above float64) float64 {
	switch {
	case p <= 0.10:
		return p / 0.10 * below
	case p <= 0.50:
		return below + (p-0.10)/0.40*(0.50-below)
	case p <= 0.90:
		return 0.50 + (p-0.50)/0.40*(0.50-above)
	}
	return 1 - (1-p)/0.10*above
}

// level widens a percentile for the few separate outcomes it is read from: the
// next one falls outside the most extreme of n one time in n+1 at each end.
func level(p float64, n int) float64 {
	if p == 0.5 {
		return p
	}
	if n < 2 {
		return math.Round(p)
	}
	q := (p*float64(n+1) - 1) / float64(n-1)
	return math.Max(0, math.Min(1, q))
}

// sample is a sorted list of outcomes.
type sample []float64

func (x *sample) add(v float64) {
	i := sort.SearchFloat64s(*x, v)
	*x = append(*x, 0)
	copy((*x)[i+1:], (*x)[i:])
	(*x)[i] = v
}

func (x sample) at(q float64) float64 {
	pos := q * float64(len(x)-1)
	i := int(pos)
	if i+1 >= len(x) {
		return x[len(x)-1]
	}
	return x[i] + (pos-float64(i))*(x[i+1]-x[i])
}

func averages(past sample, sigma float64) (mean, gain, loss float64) {
	var up, down float64
	for _, z := range past {
		if r := math.Expm1(z * sigma); r > 0 {
			gain += r
			up++
		} else {
			loss -= r
			down++
		}
	}
	mean = (gain - loss) / float64(len(past))
	return mean, gain / math.Max(1, up), loss / math.Max(1, down)
}

// score counts how the ranges given on some days turned out.
func score(b Bars, days []Day, h int, reports bool) Record {
	var r Record
	var held, below, low, high, slipped float64
	lastEnd := -1
	for _, d := range days {
		if !d.Known || reports && !d.Report {
			continue
		}
		if r.N == 0 {
			r.From = b.Dates[d.T]
		}
		r.N++
		r.To = b.Dates[d.T+h]
		if d.T >= lastEnd {
			r.Separate++
			lastEnd = d.T + h
		}
		switch {
		case d.Return < d.Lo:
			below++
		case d.Return <= d.Hi:
			held++
		}
		start := b.Close[d.T]
		lo, hi := start*math.Exp(d.Lo), start*math.Exp(d.Hi)
		wentLow, wentHigh := false, false
		for k := d.T + 1; k <= d.T+h; k++ {
			if !wentLow && b.Low[k] > 0 && b.Low[k] <= lo {
				wentLow = true
				low++
				if b.Open[k] > 0 && start-b.Open[k] > 1.1*(start-lo) {
					slipped++
				}
			}
			wentHigh = wentHigh || b.High[k] >= hi
		}
		if wentHigh {
			high++
		}
	}
	if r.N == 0 {
		return r
	}
	n := float64(r.N)
	r.Held, r.Below, r.TouchLow, r.TouchHigh = held/n, below/n, low/n, high/n
	if low > 0 {
		r.Slipped = slipped / low
	}
	r.HeldLow, r.HeldHigh = wilson(r.Held, float64(r.Separate))
	return r
}

// wilson is the 95% interval of a share seen in n separate tries.
func wilson(p, n float64) (lo, hi float64) {
	const z = 1.96
	mid := (p + z*z/(2*n)) / (1 + z*z/n)
	half := z * math.Sqrt(p*(1-p)/n+z*z/(4*n*n)) / (1 + z*z/n)
	return mid - half, mid + half
}
