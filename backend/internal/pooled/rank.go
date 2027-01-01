package pooled

import (
	"context"
	"errors"
	"math"
	"runtime"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/gbm"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/model"
)

// RankKeys are asset-specific inputs. Market-wide inputs (VIX, rates) are
// identical for every asset on a date, so they carry no cross-sectional
// information and are excluded.
var RankKeys = []string{
	"ret_1", "ret_5", "ret_21", "ret_63", "mom_12_1", "mom_vol", "dist_sma20", "dist_sma50", "dist_sma200",
	"sma50_200", "adx_dir", "rsi14", "bb_z20", "stoch14", "macd_hist", "vol_21", "vol_ratio", "atr_pct",
	"dist_52w_high", "dist_52w_low", "volume_z", "obv_flow", "earn_soon", "pead", "earn_react", "beat4",
	"funding_7d", "funding_z",
}

// coreRankKeys must be defined for an asset to be ranked on a date.
var coreRankKeys = []string{"ret_21", "ret_63", "vol_21"}

const minCrossSection = 5

// RankModel ranks a universe of assets by their chance of beating the
// universe median over the horizon.
type RankModel struct {
	Universe   string         `json:"universe"`
	Label      string         `json:"label"` // what "beat the median" is measured on
	Horizon    string         `json:"horizon"`
	Bars       int            `json:"bars"`
	Keys       []string       `json:"keys"`
	Labels     []string       `json:"labels"`
	Final      Fold           `json:"final"`
	Lambda     float64        `json:"lambda"`
	Assets     []string       `json:"assets"`
	Validation RankValidation `json:"validation"`
	AsOf       string         `json:"asOf"`
	Live       []RankItem     `json:"live"`
	TrainedAt  time.Time      `json:"trainedAt"`
}

type RankValidation struct {
	Rules      int           `json:"rules"`  // the rankRules that gave the status
	Status     string        `json:"status"` // validated | weak | no_edge
	StatusNote string        `json:"statusNote"`
	TestFrom   string        `json:"testFrom"`
	TestTo     string        `json:"testTo"`
	Rows       int           `json:"rows"`
	MeanIC     float64       `json:"meanIc"`    // average Spearman rank correlation, forecast vs outcome, over every start day
	ICTStat    float64       `json:"icTStat"`   // allows for the overlap between start days
	ICPValue   float64       `json:"icPValue"`  // one-sided: chance of a correlation this high from luck alone
	ICHitRate  float64       `json:"icHitRate"` // share of dates with IC > 0
	Periods    int           `json:"periods"`   // separate (non-overlapping) periods in the test
	LaterP     float64       `json:"laterP"`    // ICPValue of the later half of the test alone
	HitRate    float64       `json:"hitRate"`   // P>0.5 ⇔ beat the median
	TopExcess  float64       `json:"topExcess"` // avg top-quintile return minus universe average, per period
	BotExcess  float64       `json:"botExcess"`
	Deciles    []DecileStat  `json:"deciles"`
	Strategy   RankStrategy  `json:"strategy"`
	Metrics    model.Metrics `json:"metrics"`
	// Beta-neutral view: how much of the top fifth's edge survives after
	// removing what its market exposure alone would have earned.
	TopAlpha float64 `json:"topAlpha"`
	TopBeta  float64 `json:"topBeta"`
	// Net is that edge after fees, the figure that decides whether the ranking
	// could have paid. Calm is the same for a yardstick that needs no model:
	// always buying the least volatile fifth on the same dates.
	Net  Edge `json:"net"`
	Calm Edge `json:"calm"`
	// OverCalmP is the chance that a lead over the yardstick this large is luck.
	OverCalmP float64 `json:"overCalmP"`
}

// Edge is what buying the top fifth earned over the whole group in one period,
// after fees and without the market's own moves.
type Edge struct {
	Mean   float64 `json:"mean"`
	T      float64 `json:"t"`      // allows for the overlap between start days
	P      float64 `json:"p"`      // one-sided: chance of one this high from luck alone
	LaterP float64 `json:"laterP"` // the same for the later half of the test alone
	IC     float64 `json:"ic"`     // average rank correlation of the order behind it
}

type DecileStat struct {
	Decile    int     `json:"decile"` // 1 = lowest forecast, 10 = highest
	N         int     `json:"n"`
	AvgExcess float64 `json:"avgExcess"`
	BeatRate  float64 `json:"beatRate"`
}

type RankStrategy struct {
	CostPerTrade float64 `json:"costPerTrade"` // each side
	CAGR         float64 `json:"cagr"`
	BenchCAGR    float64 `json:"benchCagr"`
	Sharpe       float64 `json:"sharpe"`
	BenchSharpe  float64 `json:"benchSharpe"`
	MaxDrawdown  float64 `json:"maxDrawdown"`
	BenchMaxDD   float64 `json:"benchMaxDrawdown"`
	Turnover     float64 `json:"turnover"` // average share of the basket replaced per rebalance
	// BreakEvenCost is the cost per trade (each side) at which the top
	// fifth's edge over the universe would be used up by trading.
	BreakEvenCost float64   `json:"breakEvenCost"`
	Equity        []float64 `json:"equity"`
	Bench         []float64 `json:"bench"`
	Dates         []string  `json:"dates"`
}

type RankItem struct {
	Symbol         string       `json:"symbol"`
	Name           string       `json:"name"`
	Price          float64      `json:"price"`
	LastDate       string       `json:"lastDate"`
	POutperform    float64      `json:"pOutperform"`
	Rank           int          `json:"rank"`
	Of             int          `json:"of"`
	ExpectedExcess float64      `json:"expectedExcess"` // historical avg excess of this forecast decile
	Drivers        []RankDriver `json:"drivers"`
}

type RankDriver struct {
	Key          string  `json:"key"`
	Label        string  `json:"label"`
	Value        float64 `json:"value"`      // raw input value
	Percentile   float64 `json:"percentile"` // 0..1 within the universe today
	Contribution float64 `json:"contribution"`
}

// crossSection is the set of rankable assets on one date.
type crossSection struct {
	date   string
	assets []int
	ts     []int
	x      [][]float64 // rank-normalised inputs
	raw    [][]float64
	pct    [][]float64
}

// detail=false skips the raw values and percentiles that only the live
// ranking displays, which matters at S&P 500 scale.
func buildCrossSection(date string, assets []*Asset, keys []string, needLabel int, detail bool) *crossSection {
	cs := &crossSection{date: date}
	for ai, a := range assets {
		t, ok := a.dateIdx[date]
		if !ok || t+needLabel >= len(a.Dates) || !a.IsMember(date) {
			continue
		}
		good := true
		for _, k := range coreRankKeys {
			if c := a.Raw[k]; c == nil || math.IsNaN(c[t]) {
				good = false
				break
			}
		}
		if good {
			cs.assets, cs.ts = append(cs.assets, ai), append(cs.ts, t)
		}
	}
	n := len(cs.assets)
	if n < minCrossSection {
		return nil
	}
	cs.x = make([][]float64, n)
	flat := make([]float64, n*len(keys))
	for i := range cs.x {
		cs.x[i] = flat[i*len(keys) : (i+1)*len(keys) : (i+1)*len(keys)]
	}
	if detail {
		cs.raw, cs.pct = make([][]float64, n), make([][]float64, n)
		for i := range cs.raw {
			cs.raw[i], cs.pct[i] = make([]float64, len(keys)), make([]float64, len(keys))
		}
	}
	col := make([]float64, n)
	vals := make([]float64, n)
	idx := make([]int, n)
	ord := make([]int, n)
	for j, k := range keys {
		m := 0
		for i, ai := range cs.assets {
			v := math.NaN()
			if c := assets[ai].Raw[k]; c != nil {
				v = c[cs.ts[i]]
			}
			col[i] = v
			if !math.IsNaN(v) {
				vals[m], idx[m] = v, i
				m++
			}
		}
		// Rank among assets that have this input; others stay at 0 (median).
		o := ord[:m]
		for q := range o {
			o[q] = q
		}
		sort.Slice(o, func(a, b int) bool { return vals[o[a]] < vals[o[b]] })
		for r := 0; r < m; {
			e := r
			for e+1 < m && vals[o[e+1]] == vals[o[r]] {
				e++
			}
			avg := float64(r+e) / 2
			for q := r; q <= e; q++ {
				i := idx[o[q]]
				pc := 0.5
				if m > 1 {
					pc = avg / float64(m-1)
					cs.x[i][j] = 2*pc - 1
				}
				if detail {
					cs.pct[i][j] = pc
				}
			}
			r = e + 1
		}
		if detail {
			for i := range cs.assets {
				cs.raw[i][j] = col[i]
				if math.IsNaN(col[i]) {
					cs.pct[i][j] = math.NaN()
				}
			}
		}
	}
	return cs
}

// rankStride is the sampling interval in bars: about five samples per horizon,
// and a divisor of it, so that every (bars/stride)-th sample is exactly one
// horizon apart and rebalances never overlap.
func rankStride(bars int) int {
	s := max(1, bars/5)
	for bars%s != 0 {
		s--
	}
	return s
}

// rankWindow is where the training window starts, on a fixed day: 1 January,
// `years` years before 2026. A start that moved with the calendar would shift
// every sampled date, and with them the ranking's test result, each day; one
// that moved each year would drop a year of evidence every 1 January. So the
// window grows instead.
func rankWindow(years int) string { return addYears("2026-01-01", -years) }

// halfYears splits the dates from `from` on at every 1 January and 1 July, so
// that a test period keeps its model from one day's training to the next.
func halfYears(dates []string, from string) [][2]string {
	var out [][2]string
	half := ""
	for _, d := range dates[sort.SearchStrings(dates, from):] {
		h := d[:4] + "a"
		if d[5:7] >= "07" {
			h = d[:4] + "b"
		}
		if h != half {
			out, half = append(out, [2]string{d, d}), h
		}
		out[len(out)-1][1] = d
	}
	return out
}

// TrainRank fits and validates a ranking model for one universe.
func TrainRank(ctx context.Context, universe string, h market.Horizon, assets []*Asset, cfg DirConfig) (*RankModel, error) {
	keys := RankKeys
	windowStart := rankWindow(cfg.Years)
	computeBetas(assets)
	dateSet := map[string]bool{}
	for _, a := range assets {
		for _, d := range a.Dates {
			if d >= windowStart {
				dateSet[d] = true
			}
		}
	}
	var allDates []string
	for d := range dateSet {
		allDates = append(allDates, d)
	}
	sort.Strings(allDates)
	stride := rankStride(h.Bars)

	var rows []row
	for di := 0; di < len(allDates); di += stride {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		cs := buildCrossSection(allDates[di], assets, keys, h.Bars, false)
		if cs == nil {
			continue
		}
		fwd := make([]float64, len(cs.assets))
		mkt := 0.0
		for i, ai := range cs.assets {
			a := assets[ai]
			fwd[i] = a.Close[cs.ts[i]+h.Bars]/a.Close[cs.ts[i]] - 1
			mkt += fwd[i]
		}
		mkt /= float64(len(fwd))
		// Beta-neutral label: beating the median after removing what the
		// asset's market exposure alone explains. Otherwise, in a rising
		// market, the model learns to pick high-beta names, which is a
		// leveraged market bet rather than skill.
		resid := make([]float64, len(fwd))
		betas := make([]float64, len(fwd))
		for i, ai := range cs.assets {
			betas[i] = 1
			if b := assets[ai].beta; b != nil {
				betas[i] = b[cs.ts[i]]
			}
			resid[i] = fwd[i] - betas[i]*mkt
		}
		med := model.Quantile(resid, 0.5)
		for i, ai := range cs.assets {
			y := 0.0
			if resid[i] > med {
				y = 1
			}
			a := assets[ai]
			rows = append(rows, row{asset: ai, t: cs.ts[i], date: cs.date, labelEnd: a.Dates[cs.ts[i]+h.Bars], x: cs.x[i], y: y,
				fwd: fwd[i], resid: resid[i], beta: betas[i]})
		}
	}
	dates := uniqueDates(rows)
	if len(dates) < 300 {
		return nil, errors.New("not enough cross-sectional history")
	}
	blocks := halfYears(dates, addYears(dates[0], cfg.MinYears))
	if len(blocks) == 0 {
		return nil, errors.New("not enough cross-sectional history for validation")
	}
	m := &RankModel{Universe: universe, Horizon: h.Key, Bars: h.Bars, Keys: keys, TrainedAt: time.Now().UTC(),
		Label: "beta-neutral excess return vs the universe median"}
	for _, k := range keys {
		m.Labels = append(m.Labels, labelFor(k))
	}
	for _, a := range assets {
		m.Assets = append(m.Assets, a.Symbol)
	}
	m.Lambda = chooseLambda(rows, blocks[0][0])

	pred := make([]float64, len(rows))
	for i := range pred {
		pred[i] = math.NaN()
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	var ferr error
	var mu sync.Mutex
	for _, b := range blocks {
		sem <- struct{}{}
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func(from, to string) {
			defer wg.Done()
			defer func() { <-sem }()
			f, _, err := fitRows(rows, func(r *row) bool { return r.labelEnd <= from }, m.Lambda)
			if err != nil {
				mu.Lock()
				ferr = err
				mu.Unlock()
				return
			}
			for i := range rows {
				if rows[i].date >= from && rows[i].date <= to {
					pred[i] = f.Prob(rows[i].x)
				}
			}
		}(b[0], b[1])
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if ferr != nil {
		return nil, ferr
	}
	// A universe holds one kind of market.
	class := assets[0].Class
	cost := cfg.RankCost
	if cost <= 0 {
		cost = RankCost(class)
	}
	vol := slices.Index(keys, "vol_21")
	calm := make([]float64, len(rows))
	for i := range rows {
		calm[i] = -rows[i].x[vol]
	}
	m.Validation = evaluateRank(rows, pred, calm, h, stride, blocks, cost, market.BarsPerYear(class))
	final, _, err := fitRows(rows, func(*row) bool { return true }, m.Lambda)
	if err != nil {
		return nil, err
	}
	m.Final = *final
	m.liveRanking(assets)
	return m, nil
}

// evaluateRank turns out-of-sample forecasts into cross-sectional metrics
// and a long-only top-quintile strategy versus the equal-weight universe.
//
// calm is the yardstick's forecast for each row: higher for a calmer asset.
func evaluateRank(rows []row, pred, calm []float64, h market.Horizon, stride int, blocks [][2]string, cost, barsPerYear float64) RankValidation {
	none := Edge{P: 1, LaterP: 1}
	v := RankValidation{Rules: rankRules, TestTo: blocks[len(blocks)-1][1], Strategy: RankStrategy{CostPerTrade: cost}, ICPValue: 1, LaterP: 1, Net: none, Calm: none, OverCalmP: 1}
	byDate := map[string][]int{}
	var p, y, base []float64
	for i := range rows {
		if math.IsNaN(pred[i]) {
			continue
		}
		byDate[rows[i].date] = append(byDate[rows[i].date], i)
		p, y, base = append(p, pred[i]), append(y, rows[i].y), append(base, 0.5)
	}
	var dates []string
	for d := range byDate {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	v.Rows = len(p)
	if len(dates) == 0 {
		v.Status, v.StatusNote = rankStatus(v)
		return v
	}
	v.TestFrom = dates[0]
	// Dates are sampled every `stride` bars, so outcomes overlap for `step` of them.
	step := h.Bars / stride
	index := make(map[string]int, len(dates))
	for i, d := range dates {
		index[d] = i
	}
	day := make([]int, 0, len(p))
	for i := range rows {
		if !math.IsNaN(pred[i]) {
			day = append(day, index[rows[i].date])
		}
	}
	v.Metrics = model.ComputeMetricsN(p, y, base, day, step, len(dates)/step)
	hit := 0.0
	for i := range p {
		if (p[i] > 0.5) == (y[i] == 1) {
			hit++
		}
	}
	v.HitRate = hit / float64(len(p))

	dec := make([]DecileStat, 10)
	for i := range dec {
		dec[i].Decile = i + 1
	}
	ics := make([]float64, len(dates))
	baskets := make([]basket, len(dates))
	calmICs, calmest := make([]float64, len(dates)), make([]basket, len(dates))
	for di, d := range dates {
		ids := byDate[d]
		n := len(ids)
		ps, fw := make([]float64, n), make([]float64, n)
		mean := 0.0
		for k, i := range ids {
			ps[k], fw[k] = pred[i], rows[i].fwd
			mean += fw[k]
		}
		mean /= float64(n)
		// Deciles of the forecast within the day's cross-section.
		pr := ranks(ps)
		for k := range ids {
			dk := min(9, int(pr[k]*10/float64(n)))
			dec[dk].N++
			dec[dk].AvgExcess += fw[k] - mean
			if rows[ids[k]].y == 1 {
				dec[dk].BeatRate++
			}
		}
		res := make([]float64, n)
		for k, i := range ids {
			res[k] = rows[i].resid
		}
		ics[di] = spearman(ps, res) // skill measured on beta-neutral outcomes
		order := highestFirst(ps)
		q := max(1, n/5)
		top, bot, topRes, topBeta, allRes := 0.0, 0.0, 0.0, 0.0, 0.0
		held := map[int]bool{}
		for k := 0; k < q; k++ {
			top += fw[order[k]]
			bot += fw[order[n-1-k]]
			topRes += res[order[k]]
			topBeta += rows[ids[order[k]]].beta
			held[rows[ids[order[k]]].asset] = true
		}
		for _, x := range res {
			allRes += x
		}
		top /= float64(q)
		bot /= float64(q)
		v.TopAlpha += topRes/float64(q) - allRes/float64(n)
		v.TopBeta += topBeta / float64(q)
		v.TopExcess += top - mean
		v.BotExcess += bot - mean
		baskets[di] = basket{date: d, held: held, ret: top, all: mean, alpha: topRes/float64(q) - allRes/float64(n)}

		cs := make([]float64, n)
		for k, i := range ids {
			cs[k] = calm[i]
		}
		calmICs[di] = spearman(cs, res)
		b := basket{held: map[int]bool{}, alpha: -allRes / float64(n)}
		for _, k := range highestFirst(cs)[:q] {
			b.alpha += res[k] / float64(q)
			b.held[rows[ids[k]].asset] = true
		}
		calmest[di] = b
	}
	for i := range dec {
		if dec[i].N > 0 {
			dec[i].AvgExcess /= float64(dec[i].N)
			dec[i].BeatRate /= float64(dec[i].N)
		}
	}
	v.Deciles = dec
	n := float64(len(dates))
	v.TopExcess, v.BotExcess, v.TopAlpha, v.TopBeta = v.TopExcess/n, v.BotExcess/n, v.TopAlpha/n, v.TopBeta/n
	v.Periods = len(dates) / step
	for _, c := range ics {
		if c > 0 {
			v.ICHitRate += 1 / n
		}
	}
	v.MeanIC, v.ICTStat, v.ICPValue = overlappingMean(ics, step)
	_, _, v.LaterP = overlappingMean(ics[len(ics)/2:], step)
	v.Strategy = simulate(baskets, step, cost, barsPerYear/float64(h.Bars))
	net, calmNet := netOfFees(baskets, step, cost), netOfFees(calmest, step, cost)
	v.Net, v.Calm = edgeOf(net, ics, step), edgeOf(calmNet, calmICs, step)
	over := make([]float64, len(net))
	for i := range net {
		over[i] = net[i] - calmNet[i]
	}
	_, _, v.OverCalmP = overlappingMean(over, step)
	v.Status, v.StatusNote = rankStatus(v)
	return v
}

// basket is a universe's top fifth on one date and what it went on to earn.
type basket struct {
	date     string
	held     map[int]bool
	ret, all float64 // its return, and the whole universe's
	alpha    float64 // its lead over the universe with the market's moves taken out
}

func highestFirst(score []float64) []int {
	order := make([]int, len(score))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return score[order[a]] > score[order[b]] })
	return order
}

// changed is the share of a basket that has to be bought anew after the last one.
func (b basket) changed(last map[int]bool) float64 {
	if last == nil {
		return 1
	}
	same := 0
	for a := range b.held {
		if last[a] {
			same++
		}
	}
	return 1 - float64(same)/float64(len(b.held))
}

// netOfFees is each date's lead, less the fees for changing the basket held
// since `step` dates before.
func netOfFees(bs []basket, step int, cost float64) []float64 {
	out := make([]float64, len(bs))
	for i, b := range bs {
		var last map[int]bool
		if i >= step {
			last = bs[i-step].held
		}
		out[i] = b.alpha - 2*cost*b.changed(last)
	}
	return out
}

func edgeOf(net, ics []float64, step int) Edge {
	var e Edge
	e.Mean, e.T, e.P = overlappingMean(net, step)
	_, _, e.LaterP = overlappingMean(net[len(net)/2:], step)
	for _, c := range ics {
		e.IC += c / float64(len(ics))
	}
	return e
}

// simulate holds the top fifth for one horizon at a time. Nothing says on
// which day to begin, and one choice can look good by luck, so it averages
// the `step` ways of beginning; the curves are their geometric means.
func simulate(bs []basket, step int, cost, periodsPerYear float64) RankStrategy {
	s := RankStrategy{CostPerTrade: cost}
	periods := len(bs) / step
	if periods == 0 {
		return s
	}
	logTop, logAll := make([]float64, periods), make([]float64, periods)
	starts, excess, trades := float64(step), 0.0, 0
	for o := range step {
		eq, bench, peak, benchPeak := 0.0, 0.0, 0.0, 0.0 // logs
		var fall, benchFall float64
		var rets, alls []float64
		var held map[int]bool
		for k := range periods {
			b := bs[o+k*step]
			changed := b.changed(held)
			if held != nil {
				s.Turnover += changed
				trades++
			}
			held = b.held
			excess += b.ret - b.all
			r := math.Max(b.ret-2*cost*changed, -0.9999)
			eq, bench = eq+math.Log1p(r), bench+math.Log1p(b.all)
			peak, benchPeak = math.Max(peak, eq), math.Max(benchPeak, bench)
			fall, benchFall = math.Min(fall, eq-peak), math.Min(benchFall, bench-benchPeak)
			rets, alls = append(rets, r), append(alls, b.all)
			logTop[k] += eq / starts
			logAll[k] += bench / starts
		}
		s.MaxDrawdown += math.Expm1(fall) / starts
		s.BenchMaxDD += math.Expm1(benchFall) / starts
		s.Sharpe += model.Sharpe(rets, periodsPerYear) / starts
		s.BenchSharpe += model.Sharpe(alls, periodsPerYear) / starts
	}
	years := float64(periods) / periodsPerYear
	s.CAGR, s.BenchCAGR = math.Expm1(logTop[periods-1]/years), math.Expm1(logAll[periods-1]/years)
	if trades > 0 {
		s.Turnover /= float64(trades)
	}
	if s.Turnover > 0 {
		s.BreakEvenCost = excess / float64(periods*step) / (2 * s.Turnover)
	}
	for k := range periods {
		s.Equity, s.Bench, s.Dates = append(s.Equity, math.Exp(logTop[k])), append(s.Bench, math.Exp(logAll[k])), append(s.Dates, bs[k*step].date)
	}
	s.Equity, s.Bench, s.Dates = model.Thin(s.Equity, s.Bench, s.Dates, 300)
	return s
}

// overlappingMean averages one score per date whose outcomes overlap for
// `step` dates, with its t-statistic and one-sided chance from luck. The
// standard error is Newey and West's; the degrees of freedom are those of the
// separate periods, however many dates were sampled inside them.
func overlappingMean(x []float64, step int) (mean, t, p float64) {
	n := len(x)
	for _, v := range x {
		mean += v / float64(n)
	}
	if n/step < 2 {
		return mean, 0, 1
	}
	lags := min(n-1, 2*step)
	variance := 0.0
	for k := 0; k <= lags; k++ {
		c := 0.0
		for i := k; i < n; i++ {
			c += (x[i] - mean) * (x[i-k] - mean)
		}
		if k > 0 {
			c *= 2 * (1 - float64(k)/float64(lags+1))
		}
		variance += c
	}
	// Estimating the mean from the same dates hides part of the variance.
	b := float64(lags) / float64(n)
	variance /= 1 - b + b*b/3
	if variance <= 1e-12 {
		return mean, 0, 1
	}
	t = mean * float64(n) / math.Sqrt(variance)
	return mean, t, tUpper(t, float64(n/step-1))
}

const (
	// rankRules numbers the rules below. Raise it when they change: a ranking
	// judged by older ones isn't shown until it has been tested again.
	rankRules = 4

	rankTests     = 15 // rankings tested side by side: 5 universes, 3 horizons
	rankLuck      = 0.05
	minRankPeriod = 20
)

// RankCost is the fee for each side of a trade, with the spread: what the paper
// journal charges for the same kind of asset.
func RankCost(class market.AssetClass) float64 {
	if class == market.ClassCrypto {
		return 0.002
	}
	return 0.001
}

// rankStatus decides what may be said of a ranking. Two things are asked:
//
//   - Is the order better than guessing? The rank correlation says.
//   - Would it have paid? The top fifth's lead over the group, after fees and
//     without the market's own moves, says. A basket is a few assets, so its
//     lead is far less certain than the order is.
//
// With 15 rankings tested at once, one would pass an ordinary 1-in-20 test by
// luck more often than not, so "validated" asks 15 times as much, of both. The
// later half must show both alone at 1 in 20, or they have worn off. And it must
// beat buying the calmest fifth, which needs no model at all.
//
// These are the fourth rules. They were tightened on 31 Dec 2026, after the
// results of the ones before had been seen.
func rankStatus(v RankValidation) (status, note string) {
	s, bar := v.Strategy, rankLuck/rankTests
	switch {
	case v.ICPValue > rankLuck || v.TopExcess <= 0 || v.Periods < minRankPeriod:
		return "no_edge", "On past dates, its top picks did not reliably beat the rest. Don't pick from today's order."
	case v.Net.Mean <= 0 || s.CAGR <= max(0, s.BenchCAGR):
		return "weak", "The order was better than guessing on past dates, but buying from the top of it didn't pay after fees."
	case v.ICPValue > bar:
		return "weak", "The order leaned the right way on past dates, but not by enough to rule out luck when 15 rankings are tested."
	case v.Net.P > bar:
		return "weak", "The order was better than guessing on past dates. But what its top fifth earned over the group, after fees and without the market's own moves, could be luck."
	case v.LaterP > rankLuck || v.Net.LaterP > rankLuck:
		return "weak", "The order did well on past dates, but most of that was years ago. The later half of the test alone could be luck."
	case v.MeanIC <= v.Calm.IC || v.OverCalmP > rankLuck:
		return "weak", "The order did well on past dates, but not clearly better than just buying the calmest fifth of the group, which needs no model."
	}
	return "validated", "On past dates it hadn't seen, the order was better than guessing, and its top fifth beat the group after fees and without the market's own moves, both by more than luck is likely to give. It also beat buying the calmest fifth. That is no promise."
}

// liveRanking ranks today's cross-section with the final model.
func (m *RankModel) liveRanking(assets []*Asset) {
	latest := ""
	for _, a := range assets {
		if n := len(a.Dates); n > 0 && a.Dates[n-1] > latest {
			latest = a.Dates[n-1]
		}
	}
	m.AsOf = latest
	// Each asset contributes its own last bar if it is recent (markets on
	// different holidays). Re-key them onto a common pseudo-date.
	cutoff := addDaysStr(latest, -5)
	type cand struct {
		ai int
		t  int
	}
	var cands []cand
	for ai, a := range assets {
		n := len(a.Dates)
		if n > 0 && a.Dates[n-1] >= cutoff {
			cands = append(cands, cand{ai, n - 1})
		}
	}
	if len(cands) < minCrossSection {
		return
	}
	sub := make([]*Asset, len(cands))
	for i, c := range cands {
		a := *assets[c.ai]
		a.dateIdx = map[string]int{"live": c.t}
		sub[i] = &a
	}
	cs := buildCrossSection("live", sub, m.Keys, 0, true)
	if cs == nil {
		return
	}
	ps := make([]float64, len(cs.assets))
	for i := range cs.assets {
		ps[i] = m.Final.Prob(cs.x[i])
	}
	pr := ranks(ps)
	n := len(ps)
	for i, si := range cs.assets {
		a := sub[si]
		t := cs.ts[i]
		it := RankItem{Symbol: a.Symbol, Name: a.Name, Price: a.Close[t], LastDate: a.Dates[t], POutperform: ps[i], Of: n}
		dk := min(9, int(pr[i]*10/float64(n)))
		if dk < len(m.Validation.Deciles) {
			it.ExpectedExcess = m.Validation.Deciles[dk].AvgExcess
		}
		for j, k := range m.Keys {
			if math.IsNaN(cs.raw[i][j]) {
				continue
			}
			c := m.Final.W[j] * cs.x[i][j]
			it.Drivers = append(it.Drivers, RankDriver{Key: k, Label: m.Labels[j], Value: cs.raw[i][j], Percentile: cs.pct[i][j], Contribution: c})
		}
		sort.Slice(it.Drivers, func(x, y int) bool {
			return math.Abs(it.Drivers[x].Contribution) > math.Abs(it.Drivers[y].Contribution)
		})
		if len(it.Drivers) > 6 {
			it.Drivers = it.Drivers[:6]
		}
		m.Live = append(m.Live, it)
	}
	sort.Slice(m.Live, func(i, j int) bool { return m.Live[i].POutperform > m.Live[j].POutperform })
	for i := range m.Live {
		m.Live[i].Rank = i + 1
	}
}

// ranks returns average 0-based ranks (ties averaged).
func ranks(x []float64) []float64 {
	n := len(x)
	ord := make([]int, n)
	for i := range ord {
		ord[i] = i
	}
	sort.Slice(ord, func(a, b int) bool { return x[ord[a]] < x[ord[b]] })
	out := make([]float64, n)
	for r := 0; r < n; {
		e := r
		for e+1 < n && x[ord[e+1]] == x[ord[r]] {
			e++
		}
		for q := r; q <= e; q++ {
			out[ord[q]] = float64(r+e) / 2
		}
		r = e + 1
	}
	return out
}

func spearman(a, b []float64) float64 {
	ra, rb := ranks(a), ranks(b)
	n := float64(len(a))
	if n < 3 {
		return 0
	}
	ma, mb := (n-1)/2, (n-1)/2
	var num, da, db float64
	for i := range ra {
		num += (ra[i] - ma) * (rb[i] - mb)
		da += (ra[i] - ma) * (ra[i] - ma)
		db += (rb[i] - mb) * (rb[i] - mb)
	}
	if da == 0 || db == 0 {
		return 0
	}
	return num / math.Sqrt(da*db)
}

func addDaysStr(d string, n int) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

var keyLabels = map[string]string{
	"ret_1": "1-day return", "ret_5": "1-week return", "ret_21": "1-month return", "ret_63": "3-month return",
	"mom_12_1": "12-month momentum (ex last month)", "mom_vol": "Risk-adjusted 12-month momentum",
	"dist_sma20": "Distance from 20-day average", "dist_sma50": "Distance from 50-day average",
	"dist_sma200": "Distance from 200-day average", "sma50_200": "50-day vs 200-day average",
	"adx_dir": "Directional trend strength", "rsi14": "RSI (14)", "bb_z20": "Bollinger z-score",
	"stoch14": "Stochastic %K", "macd_hist": "MACD histogram", "vol_21": "1-month volatility",
	"vol_ratio": "Volatility regime", "atr_pct": "Average true range %", "dist_52w_high": "Distance from 52-week high",
	"dist_52w_low": "Distance from 52-week low", "volume_z": "Volume vs normal", "obv_flow": "On-balance volume flow",
	"bench_ret_21": "Benchmark 1-month return", "bench_trend": "Benchmark vs 200-day average",
	"rel_strength_63": "3-month relative strength", "vix_z": "VIX vs its norm", "vix_chg_5": "VIX 1-week change",
	"tnx_chg_21": "10-year yield 1-month change", "dxy_chg_21": "Dollar index 1-month change",
	"earn_soon": "Earnings report approaching", "pead": "Last EPS surprise (decaying)",
	"earn_react": "Last earnings price reaction (decaying)", "fng": "Crypto Fear & Greed", "fng_chg_7": "Fear & Greed 1-week change",
	"vix_term": "VIX term structure", "skew_z": "SKEW index vs norm", "vvix_z": "VVIX vs norm", "beat4": "Earnings beat streak",
	"funding_7d": "Perpetual funding (7d, annualised)", "funding_z": "Funding vs 3-month norm",
}

func labelFor(k string) string {
	if l, ok := keyLabels[k]; ok {
		return l
	}
	return k
}

// computeBetas sets each asset's trailing one-year beta to the equal-weight
// universe (members only), clipped to [0, 3]. Fewer than 120 shared days
// means beta 1.
func computeBetas(assets []*Asset) {
	sum, cnt := map[string]float64{}, map[string]int{}
	for _, a := range assets {
		r := a.Raw["ret_1"]
		if r == nil {
			continue
		}
		for t, d := range a.Dates {
			if !math.IsNaN(r[t]) && a.IsMember(d) {
				sum[d] += r[t]
				cnt[d]++
			}
		}
	}
	const minObs = 120
	for _, a := range assets {
		win := int(market.BarsPerYear(a.Class))
		n := len(a.Dates)
		a.beta = make([]float64, n)
		r := a.Raw["ret_1"]
		valid := make([]bool, n)
		mk := make([]float64, n)
		var sx, sm, sxm, smm float64
		k := 0
		for t := 0; t < n; t++ {
			if r != nil && !math.IsNaN(r[t]) && cnt[a.Dates[t]] >= minCrossSection {
				valid[t], mk[t] = true, sum[a.Dates[t]]/float64(cnt[a.Dates[t]])
				sx, sm, sxm, smm = sx+r[t], sm+mk[t], sxm+r[t]*mk[t], smm+mk[t]*mk[t]
				k++
			}
			if t >= win && valid[t-win] {
				o := t - win
				sx, sm, sxm, smm = sx-r[o], sm-mk[o], sxm-r[o]*mk[o], smm-mk[o]*mk[o]
				k--
			}
			a.beta[t] = 1
			if k >= minObs {
				fk := float64(k)
				if vm := smm - sm*sm/fk; vm > 0 {
					a.beta[t] = math.Max(0, math.Min(3, (sxm-sx*sm/fk)/vm))
				}
			}
		}
	}
}

// fitGBM trains the boosted-tree component on rows whose labels are known
// by `from`: the last 15% of those dates (purged) drive early stopping. At
// most 250k training rows are used (an even sample) to bound training time.
func fitGBM(rows []row, from string) *gbm.Model {
	var eligible []row
	for _, r := range rows {
		if r.labelEnd <= from {
			eligible = append(eligible, r)
		}
	}
	ds := uniqueDates(eligible)
	if len(ds) < 100 {
		return nil
	}
	cut := ds[len(ds)*85/100]
	var tr, va []int
	for i, r := range eligible {
		switch {
		case r.labelEnd <= cut:
			tr = append(tr, i)
		case r.date > cut:
			va = append(va, i)
		}
	}
	thin := func(idx []int, limit int) []int {
		if len(idx) <= limit {
			return idx
		}
		out := make([]int, 0, limit)
		step := float64(len(idx)) / float64(limit)
		for k := 0; k < limit; k++ {
			out = append(out, idx[int(float64(k)*step)])
		}
		return out
	}
	tr, va = thin(tr, 250000), thin(va, 60000)
	if len(tr) < 2000 || len(va) < 200 {
		return nil
	}
	X, y := make([][]float64, len(tr)), make([]float64, len(tr))
	for k, i := range tr {
		X[k], y[k] = eligible[i].x, eligible[i].y
	}
	vX, vy := make([][]float64, len(va)), make([]float64, len(va))
	for k, i := range va {
		vX[k], vy[k] = eligible[i].x, eligible[i].y
	}
	return gbm.Fit(X, y, vX, vy, gbm.DefaultParams())
}
