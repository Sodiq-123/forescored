// Package evidence says how much a live record proves. Forecasts made on the same
// day are right or wrong together, and so are forecasts whose horizons overlap,
// so hundreds of them can hold only a handful of separate tests.
package evidence

import (
	"math"
	"slices"
	"time"
)

// Point is one scored forecast: X is what is being averaged, From the day whose
// close it was made from, To the day that decided it.
type Point struct {
	From, To time.Time
	X        float64
}

// Estimate is an average and the range it could be, given how little separate
// evidence it rests on.
type Estimate struct {
	N       int     `json:"n"`       // forecasts
	Days    int     `json:"days"`    // days they were made on
	Periods int     `json:"periods"` // of those, how many don't overlap in time
	Mean    float64 `json:"mean"`
	Low     float64 `json:"low"`
	High    float64 `json:"high"`
}

// MinPeriods is how many separate periods an Estimate needs before it is judged.
// With fewer, how much the average varies is itself too poorly known.
const MinPeriods = 20

// tunedFor is the number of periods at which the range is narrowest compared
// with one that is only valid for a single look.
const tunedFor = 50

// Mean averages the points and gives a range that holds the true average with
// probability 1-alpha at every look, however often the record is checked:
//
//  1. Points are added up by day, so assets moving together count once.
//  2. The variance of that daily series allows for days close enough in time to
//     share an outcome (Newey-West, Bartlett weights over twice the span), and is
//     widened for how few such stretches there are (Kiefer & Vogelsang 2005) and
//     for how few separate periods (Student's t), whichever is more.
//  3. The range is an asymptotic confidence sequence (Waudby-Smith et al. 2021)
//     rather than the usual 1.96 standard errors. Those are right one time in
//     twenty by luck at a single look, and nearly always sooner or later at daily looks.
//
// span is the horizon in calendar days.
func Mean(ps []Point, span int, alpha float64) Estimate {
	byDay := map[int]*day{}
	for _, p := range ps {
		at := int(p.From.Unix() / 86400)
		if byDay[at] == nil {
			byDay[at] = &day{at: at}
		}
		byDay[at].n++
		byDay[at].x += p.X
	}
	days := make([]day, 0, len(byDay))
	for _, d := range byDay {
		days = append(days, *d)
	}
	slices.SortFunc(days, func(a, b day) int { return a.at - b.at })
	return estimate(days, periods(ps), span, alpha)
}

// day is the forecasts made on one day: how many, and the sum of their X.
type day struct {
	at   int // days since 1970
	n, x float64
}

func estimate(days []day, periods, span int, alpha float64) Estimate {
	e := Estimate{Days: len(days), Periods: periods}
	if len(days) == 0 {
		return e
	}
	var n, x float64
	for _, d := range days {
		n, x = n+d.n, x+d.x
	}
	e.N, e.Mean = int(n), x/n
	dev := make([]float64, len(days))
	for i, d := range days {
		dev[i] = d.x - e.Mean*d.n
	}
	reach := 2 * max(1, span)
	var v float64
	for i := range days {
		v += dev[i] * dev[i]
		for j := i + 1; j < len(days) && days[j].at-days[i].at < reach; j++ {
			v += 2 * dev[i] * dev[j] * (1 - float64(days[j].at-days[i].at)/float64(reach))
		}
	}
	if len(days) > 1 {
		v *= float64(len(days)) / float64(len(days)-1)
	}
	if span > 1 {
		v /= 0.83 // what the weights miss of the overlap between neighbouring days
	}
	b := math.Min(1, float64(reach)/float64(days[len(days)-1].at-days[0].at+reach))
	few := math.Max((1.96+2.9694*b+0.4160*b*b-0.5324*b*b*b)/1.96, student(periods))
	half := math.Sqrt(math.Max(0, v)) / n * few * everyLook(periods, alpha)
	e.Low, e.High = e.Mean-half, e.Mean+half
	return e
}

// student is how much wider Student's t makes a 95% range than the normal
// distribution does, with one variance estimated from n separate periods.
func student(n int) float64 {
	t := []float64{12.71, 4.30, 3.18, 2.78, 2.57, 2.45, 2.36, 2.31, 2.26} // 1 to 9 degrees of freedom
	df := max(1, n-1)
	if df <= len(t) {
		return t[df-1] / 1.96
	}
	return 1 + 1.36/float64(df) // within 0.5% of the table from 10 on
}

// everyLook is how many standard errors make a range that holds at every look,
// after n separate periods.
func everyLook(n int, alpha float64) float64 {
	l := -2 * math.Log(alpha)
	t := float64(max(1, n)) * (l + math.Log(l) + 1) / tunedFor
	return math.Sqrt(2 * (t + 1) / t * math.Log(math.Sqrt(t+1)/alpha))
}

// periods counts forecasts that follow one another without overlapping.
func periods(ps []Point) int {
	last := map[time.Time]time.Time{} // each day's latest outcome
	for _, p := range ps {
		if p.To.After(last[p.From]) {
			last[p.From] = p.To
		}
	}
	days := make([]time.Time, 0, len(last))
	for d := range last {
		days = append(days, d)
	}
	slices.SortFunc(days, time.Time.Compare)
	n := 0
	var end time.Time
	for _, d := range days {
		if !d.Before(end) {
			n++
			end = last[d]
		}
	}
	return n
}
