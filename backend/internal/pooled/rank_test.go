package pooled

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// weakRanking makes monthly outcomes of 15 assets that overlap from one sampled
// date to the next, and forecasts that know a little about them.
func weakRanking(dates int, skill float64) (rows []row, pred []float64) {
	rng := rand.New(rand.NewPCG(4, 2))
	const assets, step = 15, 7
	day := time.Date(2014, 1, 1, 0, 0, 0, 0, time.UTC)
	moves := make([][assets]float64, dates+step)
	for t := range moves {
		for a := range assets {
			moves[t][a] = 0.02 * rng.NormFloat64()
		}
	}
	for t := range dates {
		for a := range assets {
			fwd := 0.0
			for k := range step {
				fwd += moves[t+k][a]
			}
			rows = append(rows, row{asset: a, date: day.AddDate(0, 0, 3*t).Format("2006-01-02"), fwd: fwd, resid: fwd, beta: 1, y: float64(a % 2)})
			pred = append(pred, 0.5+0.01*(skill*fwd/0.05+rng.NormFloat64()))
		}
	}
	return rows, pred
}

// The day the training happens to run on must not decide what a ranking is
// called: one start day in seven used to be tested, whichever came up.
func TestRankingResultDoesNotDependOnTheStartDay(t *testing.T) {
	rows, pred := weakRanking(1000, 0.05)
	blocks := [][2]string{{"2014-01-01", "2023-01-01"}}
	var all, one []float64
	status := map[string]bool{}
	for skip := range 7 {
		r, p := rows[skip*15:], pred[skip*15:]
		v := evaluateRank(r, p, make([]float64, len(r)), month, 3, blocks, 0.0001, 252)
		all = append(all, v.ICTStat)
		status[v.Status] = true
		var ics []float64 // the old way: every seventh date from the first
		for d := 0; d < len(r)/15; d += 7 {
			var fwd []float64
			for _, x := range r[d*15 : d*15+15] {
				fwd = append(fwd, x.resid)
			}
			ics = append(ics, spearman(p[d*15:d*15+15], fwd))
		}
		_, tOne, _ := overlappingMean(ics, 1)
		one = append(one, tOne)
	}
	spread := func(x []float64) float64 { return slices.Max(x) - slices.Min(x) }
	if spread(one) < 1 {
		t.Fatalf("single start days agree (t %.2f), so this test shows nothing", one)
	}
	if spread(all) > 0.2 || len(status) != 1 {
		t.Errorf("t-statistic by start day %.2f, statuses %v", all, status)
	}
}

func TestRankTestPeriodsStayPut(t *testing.T) {
	if got := rankWindow(16); got != "2010-01-01" {
		t.Errorf("window starts %s", got)
	}
	dates := []string{"2019-05-01", "2019-12-31", "2020-01-02", "2020-06-30", "2020-07-01", "2020-07-02"}
	want := [][2]string{{"2019-12-31", "2019-12-31"}, {"2020-01-02", "2020-06-30"}, {"2020-07-01", "2020-07-02"}}
	if got := halfYears(dates, "2019-08-15"); !reflect.DeepEqual(got, want) {
		t.Errorf("test periods %v, want %v", got, want)
	}
}

func TestRankStatus(t *testing.T) {
	good := RankValidation{ICPValue: 0.001, LaterP: 0.02, TopExcess: 0.01, MeanIC: 0.08, Periods: 60,
		Net: Edge{Mean: 0.01, P: 0.001, LaterP: 0.02}, Calm: Edge{IC: 0.03}, OverCalmP: 0.02,
		Strategy: RankStrategy{CostPerTrade: 0.001, Turnover: 0.5, CAGR: 0.12, BenchCAGR: 0.08}}
	for name, c := range map[string]struct {
		change func(*RankValidation)
		want   string
	}{
		"good":                       {func(*RankValidation) {}, "validated"},
		"lost money, but less":       {func(v *RankValidation) { v.Strategy.CAGR, v.Strategy.BenchCAGR = -0.055, -0.2 }, "weak"},
		"made less than the group":   {func(v *RankValidation) { v.Strategy.CAGR = 0.05 }, "weak"},
		"fees or market risk eat it": {func(v *RankValidation) { v.Net.Mean = -0.0001 }, "weak"},
		"passes one test, not 15":    {func(v *RankValidation) { v.ICPValue = 0.02 }, "weak"},
		"worn off since":             {func(v *RankValidation) { v.LaterP = 0.2 }, "weak"},
		"no better than guessing":    {func(v *RankValidation) { v.ICPValue = 0.2 }, "no_edge"},
		"too few separate periods":   {func(v *RankValidation) { v.Periods = 12 }, "no_edge"},
		"its picks trail the group":  {func(v *RankValidation) { v.TopExcess = -0.001 }, "no_edge"},
		// The weekly coin ranking that used to pass: a real order, but the money
		// it made could be luck, more so lately, and calm coins did better.
		"the basket's lead could be luck":  {func(v *RankValidation) { v.Net.P = 0.07 }, "weak"},
		"its lead passes one test, not 15": {func(v *RankValidation) { v.Net.P = 0.02 }, "weak"},
		"its lead has worn off":            {func(v *RankValidation) { v.Net.LaterP = 0.47 }, "weak"},
		"calm assets are ordered better":   {func(v *RankValidation) { v.Calm.IC = 0.098 }, "weak"},
		"calm assets pay about as well":    {func(v *RankValidation) { v.OverCalmP = 0.3 }, "weak"},
	} {
		v := good
		c.change(&v)
		if got, note := rankStatus(v); got != c.want || got != "validated" && strings.Contains(note, "no promise") {
			t.Errorf("%s: %s (%s), want %s", name, got, note, c.want)
		}
	}
}

// A model that only finds the calm assets again must not pass: its lead over
// the yardstick is nil on every date.
func TestCopyOfTheYardstickDoesNotPass(t *testing.T) {
	rows, pred := weakRanking(1000, 3)
	blocks := [][2]string{{"2014-01-01", "2023-01-01"}}
	noise := make([]float64, len(rows))
	for i := range noise {
		noise[i] = float64((i * 7919) % 101)
	}
	if v := evaluateRank(rows, pred, noise, month, 3, blocks, 0.0001, 252); v.Status != "validated" || v.Net.IC != v.MeanIC || v.Net.Mean <= v.Calm.Mean {
		t.Fatalf("a strong order against a useless yardstick should pass: %s %+v, yardstick %+v, over it %v", v.StatusNote, v.Net, v.Calm, v.OverCalmP)
	}
	v := evaluateRank(rows, pred, pred, month, 3, blocks, 0.0001, 252)
	if v.Status != "weak" || !strings.Contains(v.StatusNote, "calmest") || math.Abs(v.Net.Mean-v.Calm.Mean) > 1e-12 {
		t.Errorf("%s: %s", v.Status, v.StatusNote)
	}
	// The market's own moves are not a lead: every asset rising alike adds none.
	for i := range rows {
		rows[i].fwd += 0.05
	}
	if up := evaluateRank(rows, pred, noise, month, 3, blocks, 0.0001, 252); up.Strategy.CAGR <= v.Strategy.CAGR || math.Abs(up.Net.Mean-v.Net.Mean) > 1e-12 {
		t.Errorf("a rising market changed the lead: %v, was %v", up.Net.Mean, v.Net.Mean)
	}
}

// Each date pays for what changed since the basket held one horizon before.
func TestNetOfFees(t *testing.T) {
	a, b := map[int]bool{1: true, 2: true}, map[int]bool{2: true, 3: true}
	got := netOfFees([]basket{{held: a, alpha: 0.1}, {held: a, alpha: 0.1}, {held: a, alpha: 0.1}, {held: b, alpha: 0.1}}, 2, 0.01)
	for i, want := range []float64{0.08, 0.08, 0.1, 0.09} {
		if math.Abs(got[i]-want) > 1e-12 {
			t.Errorf("date %d: %v, want %v", i, got[i], want)
		}
	}
}

// Overlapping outcomes repeat each other, so a naive test would find
// "significant" averages in noise far more often than it claims to.
func TestOverlappingMeanIsHonest(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 9))
	const tries, n, step = 2000, 420, 7
	found := 0
	for range tries {
		e := make([]float64, n+step)
		for i := range e {
			e[i] = rng.NormFloat64()
		}
		x := make([]float64, n)
		for i := range x {
			for k := range step {
				x[i] += e[i+k]
			}
		}
		if _, _, p := overlappingMean(x, step); p <= 0.05 {
			found++
		}
	}
	if share := float64(found) / tries; share < 0.02 || share > 0.075 {
		t.Errorf("noise passes a 5%% test %.1f%% of the time", 100*share)
	}
}

// A lucky start day must not stand for the rest.
func TestSimulateAveragesEveryStart(t *testing.T) {
	a, b := map[int]bool{1: true}, map[int]bool{2: true}
	var bs []basket
	for i, r := range []float64{1, 0, 0.21, 0.21} {
		held := a
		if i == 3 {
			held = b // the second start swaps its basket once
		}
		bs = append(bs, basket{date: fmt.Sprintf("2020-01-0%d", i+1), held: held, ret: r})
	}
	s := simulate(bs, 2, 0, 2) // two periods a year, so one year
	if want := math.Sqrt(2*1.21*1.21) - 1; math.Abs(s.CAGR-want) > 1e-9 {
		t.Errorf("a year earned %.4f, want %.4f", s.CAGR, want)
	}
	if s.Turnover != 0.5 || len(s.Equity) != 2 {
		t.Errorf("turnover %.2f over %d periods", s.Turnover, len(s.Equity))
	}
	if costly := simulate(bs, 2, 0.01, 2); costly.CAGR >= s.CAGR || costly.BenchCAGR != 0 {
		t.Errorf("costs must lower the basket only: %+v", costly)
	}
}
