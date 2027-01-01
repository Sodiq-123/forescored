package pooled

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/gbm"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/model"
)

// Big-move warnings answer "is an unusually big move likely?", whichever way it
// goes. Which way prices go is close to unpredictable, but rough spells last
// and earnings are scheduled, so how far they go is not. "Big" is a move larger
// than four in five of the asset's own over the same stretch in the past year.

const (
	// WarnAt is the chance of a big move from which the app warns: one and a
	// half times the usual one in five. Fixed before the test.
	WarnAt = 0.30

	// warnRules numbers how a model is trained, tested and matched to assets.
	// Raise it when that changes: a model stored under older rules isn't used
	// until it has been trained and tested again.
	warnRules = 3

	warnFrom     = "2008-01-01" // first day learned from
	warnTestFrom = "2023-01-01" // nothing about the models was chosen on data from here on
)

// warnPassed lists the pools and horizons whose warnings beat the base rate, the
// yardstick and the simple rule on data from 2023 to 2026, with a correction for
// the nine tried (31 Dec 2026, DECISIONS.md). One that failed isn't let in by
// being tested again every day; one that passed is dropped if it stops beating them.
var warnPassed = map[string]bool{
	"equity/1d": true, "equity/1w": true, "equity/1m": true,
	"crypto/1d":      true,
	"commodities/1d": true, "commodities/1w": true,
}

// WarnModel gives the chance of a big move for one pool and horizon.
type WarnModel struct {
	Rules   int        `json:"rules"`
	Pool    string     `json:"pool"`
	Horizon string     `json:"horizon"`
	Bars    int        `json:"bars"`
	Keys    []string   `json:"keys"`
	Final   Fold       `json:"final"`
	Trees   *gbm.Model `json:"trees,omitempty"` // averaged with Final where that did better in development
	Assets  []string   `json:"assets"`
	Record  WarnRecord `json:"record"`
	// Outside is the record on large US shares that aren't in the pool and the
	// model never learned from, nil when none were given. Warnings on them come
	// true less often, so Record may not be quoted for them.
	Outside   *WarnRecord `json:"outside,omitempty"`
	TrainedAt time.Time   `json:"trainedAt"`
}

// WarnRecord is how the warnings did on days the models hadn't seen. The models
// learned from the real earnings dates, but on the days tested they were given
// only dates guessed from the year before.
type WarnRecord struct {
	From   string `json:"from"`
	To     string `json:"to"`
	N      int    `json:"n"`
	Assets int    `json:"assets"`
	Months int    `json:"months"` // separate calendar months in the test (quarters for a month ahead): what the evidence rests on

	Warned  float64 `json:"warned"`  // share of days with a warning
	Follows float64 `json:"follows"` // how often a big move followed one
	Normal  float64 `json:"normal"`  // how often one follows any day
	// The same for a move above the asset's middle one, the plainest meaning of
	// "bigger than usual".
	FollowsUsual float64 `json:"followsUsual"`
	NormalUsual  float64 `json:"normalUsual"`

	// The same for warnings of each strength: a chance of 60% comes true far
	// oftener than one of 30%.
	Bands []WarnBand `json:"bands"`

	AUC float64 `json:"auc"`
	// How much closer the chances were to what happened (Brier) than each rival's.
	Rivals []WarnRival `json:"rivals"`
}

// WarnBand is what followed the warnings of one strength.
type WarnBand struct {
	From    float64 `json:"from"`             // chances from here...
	To      float64 `json:"to"`               // ...to below here; 1 is no upper end
	Report  *bool   `json:"report,omitempty"` // only those with an earnings report due inside, or only those without; nil is both
	N       int     `json:"n"`
	Periods int     `json:"periods"` // separate stretches with one, each at least a month
	Follows float64 `json:"follows"`
	Outside bool    `json:"outside,omitempty"` // measured on shares outside the pool, like the one warned about
}

// The strengths kept apart, fixed before their records were looked at. A band
// with fewer warnings or separate periods than this is joined to the next.
var warnBands = []float64{WarnAt, 0.35, 0.40, 0.50, 1}

const (
	minBandN       = 200
	minBandPeriods = 20
)

// Like returns the record of warnings about as strong as p, or nil.
func (r *WarnRecord) Like(p float64, report bool) *WarnBand {
	for i := range r.Bands {
		b := &r.Bands[i]
		if p >= b.From && (p < b.To || b.To == 1) && (b.Report == nil || *b.Report == report) {
			return b
		}
	}
	return nil
}

// WarnRival is a forecast the model has to beat.
type WarnRival struct {
	Name string  `json:"name"` // base: how often big moves happen; limit: how unusual the limit is; month: last month's swings against the year's
	Gain float64 `json:"gain"` // share of the rival's Brier score removed
	P    float64 `json:"p"`    // one-sided chance of a gain this large by luck
}

// Shipped reports whether the app may warn with this model.
func (m *WarnModel) Shipped() bool {
	if m.Rules != warnRules || !warnPassed[m.Pool+"/"+m.Horizon] || len(m.Record.Rivals) == 0 {
		return false
	}
	for _, r := range m.Record.Rivals {
		if !(r.Gain > 0 && r.P < 0.025) {
			return false
		}
	}
	return true
}

// What a share or fund must trade at to be like those the warnings were tested
// on: the pool, and the S&P 500 members outside it.
const (
	minWarnPrice    = 5.0  // dollars
	minWarnTurnover = 20e6 // dollars a day, the middle day of the last three months
)

// Covers reports whether the model was tested on assets like this one, and if
// not, why not, as a sentence. Coins and commodities have to be in the pool.
func (m *WarnModel) Covers(meta market.Meta, bars []market.Bar) (ok bool, why string) {
	if slices.Contains(m.Assets, meta.Symbol) {
		return true, ""
	}
	switch meta.Class {
	case market.ClassEquity, market.ClassETF:
	case market.ClassIndex:
		return false, "Our warnings were tested on shares and funds, not on indices, so we make no call."
	case market.ClassCrypto:
		return false, fmt.Sprintf("Our warnings were tested on %d large coins, and this isn't one of them, so we make no call.", len(m.Assets))
	case market.ClassFuture:
		return false, "Our warnings weren't tested on this commodity, so we make no call."
	default:
		return false, "Our warnings weren't tested on this kind of asset, so we make no call."
	}
	if strings.Contains(meta.Symbol, ".") || meta.Currency != "" && meta.Currency != "USD" {
		return false, "Our warnings were tested on US-listed shares and funds only, so we make no call."
	}
	if meta.Class == market.ClassETF {
		return false, "We haven't tested our warnings on this fund or enough like it, so we make no call."
	}
	if !heavilyTraded(bars) {
		return false, "Our warnings were tested on large, heavily traded shares and funds. This one costs under $5 or trades too little to be like them, so we make no call."
	}
	return true, ""
}

// heavilyTraded applies both limits as of the last bar.
func heavilyTraded(bars []market.Bar) bool {
	n := len(bars)
	return n > 0 && bars[n-1].Close >= minWarnPrice && turnover(bars) >= minWarnTurnover
}

// turnover is the money traded on the middle day of the last three months.
func turnover(bars []market.Bar) float64 {
	var day []float64
	for _, b := range bars[max(0, len(bars)-63):] {
		day = append(day, b.Close*b.Volume)
	}
	if len(day) == 0 {
		return 0
	}
	slices.Sort(day)
	return day[len(day)/2]
}

// WarnForecast is one asset's chance of a big move.
type WarnForecast struct {
	P      float64
	Limit  float64     // a move beyond this is big (absolute log return)
	Usual  float64     // the middle move
	Record *WarnRecord // the test on assets like this one: see RecordFor
	Like   *WarnBand   // of it, the warnings about this strong; nil when this isn't one, or none like it were tested
}

// RecordFor is the test that speaks for an asset: the pool's for its members,
// and the outside one for other shares. Only two other funds were ever in that,
// so for a fund outside the pool there is none, and like is false.
func (m *WarnModel) RecordFor(meta market.Meta) (rec *WarnRecord, like bool) {
	switch {
	case slices.Contains(m.Assets, meta.Symbol):
		return &m.Record, true
	case meta.Class == market.ClassEquity && m.Outside != nil:
		return m.Outside, true
	}
	return &m.Record, false
}

// Forecast reads the latest bar. ok is false when the history is too short.
func (m *WarnModel) Forecast(in WarnInput) (f WarnForecast, ok bool) {
	n := len(in.Bars)
	if n == 0 || !slices.Equal(m.Keys, warnKeys) {
		return f, false
	}
	t := buildWarnTable(in, m.Bars, in.Bars[n-1].Date)
	x := t.x[n-1]
	if x == nil {
		return f, false
	}
	f = WarnForecast{P: m.prob(x), Limit: t.limit[n-1], Usual: t.usual[n-1]}
	rec, like := m.RecordFor(in.Meta)
	if f.Record = rec; like && f.P >= WarnAt {
		f.Like = rec.Like(f.P, x[reportInput] == 1)
	}
	return f, true
}

func (m *WarnModel) prob(x []float64) float64 {
	p := m.Final.Prob(x)
	if m.Trees != nil {
		p = (p + m.Trees.Prob(x)) / 2
	}
	return p
}

// warnRows are the training rows; fwd holds the size of the move against the
// middle one, so that above 1 is bigger than usual.
func warnRows(ctx context.Context, ins []WarnInput, h, stride int) ([]row, error) {
	byAsset := make([][]row, len(ins))
	each(ctx, len(ins), func(a int) {
		t := buildWarnTable(ins[a], h, warnFrom)
		for i := 0; i+h < len(t.dates); i += stride {
			if r, ok := t.row(a, i, h); ok {
				byAsset[a] = append(byAsset[a], r)
			}
		}
	})
	return slices.Concat(byAsset...), ctx.Err()
}

// row is the day of bar i with what followed it. ok is false without inputs.
func (t *warnTable) row(asset, i, h int) (r row, ok bool) {
	move := math.Abs(t.lc[i+h] - t.lc[i])
	if t.x[i] == nil || math.IsNaN(move) || math.IsInf(move, 0) {
		return r, false
	}
	y := 0.0
	if move > t.limit[i] {
		y = 1
	}
	return row{asset: asset, t: i, date: t.dates[i], labelEnd: t.dates[i+h], x: t.x[i], y: y, fwd: move / t.usual[i]}, true
}

// each calls f for 0 to n-1, as many at once as there are processors.
func each(ctx context.Context, n int, f func(i int)) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i := range n {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			if ctx.Err() == nil {
				f(i)
			}
		})
	}
	wg.Wait()
}

// TrainWarn fits a warning model and scores it from 2023 on, refitted every
// January and July on outcomes known by then. Every date is fixed, so the
// record doesn't depend on the day the training runs. Nothing is learned from
// outside: the same refits are tested on it, for the record of such assets.
func TrainWarn(ctx context.Context, pool string, h market.Horizon, ins, outside []WarnInput) (*WarnModel, error) {
	stride := 1
	if h.Bars > 7 {
		stride = 4
	}
	rows, err := warnRows(ctx, ins, h.Bars, stride)
	if err != nil {
		return nil, err
	}
	// The same days with only the report dates that could have been guessed.
	guessed := make([]WarnInput, len(ins))
	for i, in := range ins {
		in.Ahead = guessedReports(in.Reports)
		guessed[i] = in
	}
	asked, err := warnRows(ctx, guessed, h.Bars, stride)
	if err != nil {
		return nil, err
	}
	m := &WarnModel{Rules: warnRules, Pool: pool, Horizon: h.Key, Bars: h.Bars, Keys: warnKeys, TrainedAt: time.Now().UTC()}
	last := ""
	for _, in := range ins {
		m.Assets = append(m.Assets, in.Meta.Symbol)
	}
	for i := range rows {
		last = max(last, rows[i].date)
	}
	if last < warnTestFrom {
		return nil, errors.New("no days to test on")
	}
	limit, month := pickInput(rows, limitInput), pickInput(rows, monthInput)
	lambda := chooseLambda(rows, warnTestFrom)
	lambdaLimit, lambdaMonth := chooseLambda(limit, warnTestFrom), chooseLambda(month, warnTestFrom)

	refits := refitDates(warnTestFrom, last)
	folds := make([]*WarnModel, len(refits))
	p := make([]float64, len(rows))
	rivals := map[string][]float64{"base": make([]float64, len(rows)), "limit": make([]float64, len(rows)), "month": make([]float64, len(rows))}
	var tested []int
	for k, from := range refits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		to := "9999"
		if k+1 < len(refits) {
			to = refits[k+1]
		}
		fold, base, err := fitWarn(rows, pool, from, lambda)
		if err != nil {
			return nil, err
		}
		folds[k] = fold
		known := func(r *row) bool { return r.labelEnd < from }
		l, _, err := fitRows(limit, known, lambdaLimit)
		if err != nil {
			return nil, err
		}
		mo, _, err := fitRows(month, known, lambdaMonth)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			if d := rows[i].date; d >= from && d < to {
				tested = append(tested, i)
				p[i] = fold.prob(asked[i].x)
				rivals["base"][i], rivals["limit"][i], rivals["month"][i] = base, l.Prob(limit[i].x), mo.Prob(month[i].x)
			}
		}
	}
	m.Record = warnRecord(asked, tested, p, rivals, h.Bars)
	if m.Outside, err = outsideRecord(ctx, folds, refits, outside, h.Bars, stride); err != nil {
		return nil, err
	}
	final, _, err := fitWarn(rows, pool, "9999-12-31", lambda)
	if err != nil {
		return nil, err
	}
	m.Final, m.Trees = final.Final, final.Trees
	return m, nil
}

// refitDates are every January and July from the first year to the last day's.
func refitDates(from, last string) (out []string) {
	for y := from[:4]; y <= last[:4]; y = addYears(y, 1) {
		out = append(out, y+"-01-01", y+"-07-01")
	}
	return out
}

// fitWarn fits the model on the outcomes known before a day, and says how often
// big moves had come by then.
func fitWarn(rows []row, pool, before string, lambda float64) (*WarnModel, float64, error) {
	f, base, err := fitRows(rows, func(r *row) bool { return r.labelEnd < before }, lambda)
	if err != nil {
		return nil, 0, err
	}
	m := &WarnModel{Final: *f}
	if pool == PoolCommodities {
		m.Trees = fitGBM(rows, addDaysStr(before, -1))
	}
	return m, base, nil
}

// walkWarn gives each day's chance from the refit in use then, with only the
// report dates that could have been guessed, on the days an asset was traded
// enough to be warned about. The days are in the order of the assets.
func walkWarn(ctx context.Context, folds []*WarnModel, refits []string, ins []WarnInput, h, stride int) (rows []row, p []float64, err error) {
	days, chances := make([][]row, len(ins)), make([][]float64, len(ins))
	each(ctx, len(ins), func(a int) {
		in := ins[a]
		in.Ahead = guessedReports(in.Reports)
		t := buildWarnTable(in, h, refits[0])
		for i := 0; i+h < len(t.dates); i += stride {
			r, ok := t.row(a, i, h)
			if !ok || !heavilyTraded(in.Bars[:i+1]) {
				continue
			}
			k := sort.Search(len(refits), func(k int) bool { return refits[k] > r.date }) - 1
			days[a], chances[a] = append(days[a], r), append(chances[a], folds[k].prob(r.x))
		}
	})
	return slices.Concat(days...), slices.Concat(chances...), ctx.Err()
}

// WarnDay is the chance of a big move given on one day of a check.
type WarnDay struct {
	Symbol, Date string
	P            float64
}

// WarnHistory gives every day's chance since a January 1st, for the pool and
// others, from models that learned only from the pool and the time before. For
// checks that need longer than a model's own test, like cmd/rangecheck's.
func WarnHistory(ctx context.Context, pool string, h market.Horizon, ins, others []WarnInput, from string) ([]WarnDay, error) {
	rows, err := warnRows(ctx, ins, h.Bars, 1)
	if err != nil {
		return nil, err
	}
	refits, lambda := refitDates(from, time.Now().UTC().Format(time.DateOnly)), chooseLambda(rows, warnTestFrom)
	folds := make([]*WarnModel, len(refits))
	for k, d := range refits {
		if folds[k], _, err = fitWarn(rows, pool, d, lambda); err != nil {
			return nil, err
		}
	}
	all := slices.Concat(ins, others)
	days, p, err := walkWarn(ctx, folds, refits, all, h.Bars, 1)
	out := make([]WarnDay, len(days))
	for i, r := range days {
		out[i] = WarnDay{all[r.asset].Meta.Symbol, r.date, p[i]}
	}
	return out, err
}

func outsideRecord(ctx context.Context, folds []*WarnModel, refits []string, ins []WarnInput, h, stride int) (*WarnRecord, error) {
	rows, p, err := walkWarn(ctx, folds, refits, ins, h, stride)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	all := make([]int, len(rows))
	for i := range all {
		all[i] = i
	}
	rec := warnRecord(rows, all, p, nil, h)
	for i := range rec.Bands {
		rec.Bands[i].Outside = true
	}
	return &rec, nil
}

// pickInput keeps one input of each row.
func pickInput(rows []row, j int) []row {
	out := make([]row, len(rows))
	for i, r := range rows {
		r.x = r.x[j : j+1 : j+1]
		out[i] = r
	}
	return out
}

func warnRecord(rows []row, tested []int, p []float64, rivals map[string][]float64, bars int) WarnRecord {
	rec := WarnRecord{From: "9999", N: len(tested)}
	if len(tested) == 0 {
		return rec
	}
	var ps, ys []float64
	var warned, follows, big, followsUsual, usual float64
	assets := map[int]bool{}
	for _, i := range tested {
		r := &rows[i]
		ps, ys = append(ps, p[i]), append(ys, r.y)
		assets[r.asset] = true
		rec.From, rec.To = min(rec.From, r.date), max(rec.To, r.date)
		above := 0.0
		if r.fwd > 1 {
			above = 1
		}
		big, usual = big+r.y, usual+above
		if p[i] >= WarnAt {
			warned++
			follows, followsUsual = follows+r.y, followsUsual+above
		}
	}
	n := float64(len(tested))
	rec.Assets, rec.AUC = len(assets), model.AUC(ps, ys)
	rec.Warned, rec.Normal, rec.NormalUsual = warned/n, big/n, usual/n
	if warned > 0 {
		rec.Follows, rec.FollowsUsual = follows/warned, followsUsual/warned
	}
	rec.Bands = warnBandsOf(rows, tested, p)
	for _, name := range []string{"base", "limit", "month"} {
		q := rivals[name]
		if q == nil {
			continue
		}
		gain, count := map[string]float64{}, map[string]float64{}
		brier := 0.0
		for _, i := range tested {
			y, b := rows[i].y, testBlock(rows[i].date, bars)
			g := (q[i] - y) * (q[i] - y)
			brier += g
			gain[b] += g - (p[i]-y)*(p[i]-y)
			count[b]++
		}
		mean, pv := blockMean(gain, count)
		rec.Rivals = append(rec.Rivals, WarnRival{Name: name, Gain: mean * n / brier, P: pv})
		rec.Months = len(count)
	}
	return rec
}

// warnBandsOf splits the warnings by strength, and by whether a report was due
// if there are enough of both kinds.
func warnBandsOf(rows []row, tested []int, p []float64) []WarnBand {
	var all []int
	kinds := map[bool][]int{}
	for _, i := range tested {
		if p[i] >= WarnAt {
			all = append(all, i)
			due := rows[i].x[reportInput] == 1
			kinds[due] = append(kinds[due], i)
		}
	}
	enough := func(ids []int) bool { return len(ids) >= minBandN && warnPeriods(rows, ids) >= minBandPeriods }
	if !enough(kinds[true]) || !enough(kinds[false]) {
		return bandsOf(rows, all, p, enough, nil)
	}
	due, not := true, false
	return append(bandsOf(rows, kinds[false], p, enough, &not), bandsOf(rows, kinds[true], p, enough, &due)...)
}

func bandsOf(rows []row, ids []int, p []float64, enough func([]int) bool, report *bool) []WarnBand {
	if len(ids) == 0 {
		return nil
	}
	var out []WarnBand
	var parts [][]int
	from := 0
	for k := 1; k < len(warnBands); k++ {
		var in []int
		for _, i := range ids {
			if p[i] >= warnBands[from] && (p[i] < warnBands[k] || warnBands[k] == 1) {
				in = append(in, i)
			}
		}
		last := k == len(warnBands)-1
		switch {
		case enough(in) || last && len(out) == 0:
			out = append(out, WarnBand{From: warnBands[from], To: warnBands[k], Report: report})
			parts = append(parts, in)
			from = k
		case last: // too few at the top: they join the band below
			out[len(out)-1].To = 1
			parts[len(parts)-1] = append(parts[len(parts)-1], in...)
		}
	}
	for k := range out {
		b := &out[k]
		b.N, b.Periods = len(parts[k]), warnPeriods(rows, parts[k])
		for _, i := range parts[k] {
			b.Follows += rows[i].y / float64(b.N)
		}
	}
	return out
}

// warnPeriods counts the stretches of at least a month, sharing no day, in which
// these forecasts were made and came due.
func warnPeriods(rows []row, ids []int) int {
	ids = slices.Clone(ids)
	slices.SortFunc(ids, func(a, b int) int { return strings.Compare(rows[a].date, rows[b].date) })
	n, next := 0, ""
	for _, i := range ids {
		if d := rows[i].date; d >= next {
			n++
			next = max(addDaysStr(d, 30), rows[i].labelEnd)
		}
	}
	return n
}

// testBlock is the stretch of the test a day belongs to. Moves of different
// assets on the same day, and of overlapping windows, aren't separate evidence,
// so a whole calendar month (a quarter for month-long moves) counts once.
func testBlock(date string, bars int) string {
	if bars <= 7 {
		return date[:7]
	}
	return fmt.Sprintf("%sQ%d", date[:4], (int(date[5]-'0')*10+int(date[6]-'0')-1)/3)
}

// blockMean is the average of values summed by block, and the one-sided chance
// of one this far above zero by luck: Student's t with the blocks as the
// independent observations.
func blockMean(sum, count map[string]float64) (mean, p float64) {
	total, n := 0.0, 0.0
	blocks := make([]string, 0, len(count))
	for b := range count {
		blocks = append(blocks, b)
	}
	sort.Strings(blocks) // the same order every time, so the last digits don't change
	for _, b := range blocks {
		total, n = total+sum[b], n+count[b]
	}
	mean = total / n
	if len(blocks) < 2 {
		return mean, 1
	}
	v := 0.0
	for _, b := range blocks {
		e := sum[b] - mean*count[b]
		v += e * e
	}
	g := float64(len(blocks))
	se := math.Sqrt(v*g/(g-1)) / n
	if se == 0 {
		return mean, 1
	}
	return mean, tUpper(mean/se, g-1)
}

// tUpper is the chance that Student's t with df degrees of freedom exceeds t,
// by Wallace's normal approximation.
func tUpper(t, df float64) float64 {
	z := (8*df + 1) / (8*df + 3) * math.Sqrt(df*math.Log1p(t*t/df))
	return 0.5 * math.Erfc(math.Copysign(z, t)/math.Sqrt2)
}

// WarnFor returns the warning model for an asset class and horizon key, or nil.
func (t *Trainer) WarnFor(class market.AssetClass, horizon string) *WarnModel {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.warn[PoolFor(class)+"/"+horizon]
}

// Warnings returns every warning model, for the page that shows the tests.
func (t *Trainer) Warnings() []*WarnModel {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]*WarnModel, 0, len(t.warn))
	for _, m := range t.warn {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Pool != out[j].Pool {
			return out[i].Pool < out[j].Pool
		}
		return hOrder(out[i].Horizon) < hOrder(out[j].Horizon)
	})
	return out
}
