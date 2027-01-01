package pooled

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/features"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/model"
)

// universe builds n synthetic assets on a shared weekday calendar ending
// today. Each has a slowly wandering drift; with signal=true momentum is
// therefore informative across assets, with signal=false drifts are zero.
func universe(n, bars int, signal bool, seed uint64) []*Asset {
	rng := rand.New(rand.NewPCG(seed, 7))
	var dates []string
	d := time.Now().UTC()
	for len(dates) < bars {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			dates = append(dates, d.Format("2006-01-02"))
		}
		d = d.AddDate(0, 0, -1)
	}
	for i, j := 0, len(dates)-1; i < j; i, j = i+1, j-1 {
		dates[i], dates[j] = dates[j], dates[i]
	}
	var out []*Asset
	for a := 0; a < n; a++ {
		s := &market.Series{Meta: market.Meta{Symbol: fmt.Sprintf("S%02d", a), Class: market.ClassEquity}}
		p, mu := 100.0, 0.0
		for _, dt := range dates {
			if signal {
				mu = 0.995*mu + 0.00012*rng.NormFloat64()
			}
			o := p
			p *= math.Exp(mu + 0.015*rng.NormFloat64())
			s.Bars = append(s.Bars, market.Bar{Date: dt, Open: o, High: math.Max(o, p) * 1.002, Low: math.Min(o, p) * 0.998, Close: p, Volume: 1e6 * (1 + rng.Float64())})
		}
		m := features.Build(features.Inputs{Asset: s})
		out = append(out, FromMatrix(s.Meta.Symbol, s.Meta.Symbol, market.ClassEquity, m))
	}
	return out
}

var month = market.Horizon{Key: "1m", Label: "Next month", Bars: 21}

func TestRankFindsPlantedMomentum(t *testing.T) {
	m, err := TrainRank(t.Context(), "test", month, universe(16, 3200, true, 1), DefaultDirConfig())
	if err != nil {
		t.Fatal(err)
	}
	v := m.Validation
	t.Logf("signal: IC=%.3f t=%.2f top=%.4f status=%s cagr=%.3f bench=%.3f", v.MeanIC, v.ICTStat, v.TopExcess, v.Status, v.Strategy.CAGR, v.Strategy.BenchCAGR)
	if v.MeanIC < 0.05 || v.ICTStat < 2 {
		t.Fatalf("ranking failed to find planted momentum: %+v", v)
	}
	if len(m.Live) != 16 || m.Live[0].Rank != 1 || m.Live[0].POutperform < m.Live[15].POutperform {
		t.Fatalf("bad live ranking: %+v", m.Live)
	}
}

func TestRankNoFalseEdge(t *testing.T) {
	bad := 0
	for seed := uint64(2); seed <= 4; seed++ {
		m, err := TrainRank(t.Context(), "test", month, universe(16, 3200, false, seed), DefaultDirConfig())
		if err != nil {
			t.Fatal(err)
		}
		v := m.Validation
		t.Logf("noise %d: IC=%.3f t=%.2f status=%s", seed, v.MeanIC, v.ICTStat, v.Status)
		if v.Status == "validated" {
			bad++
		}
	}
	if bad > 0 {
		t.Fatalf("ranking validated an edge on pure noise %d times", bad)
	}
}

func TestDirectionPooled(t *testing.T) {
	week := market.Horizon{Key: "1w", Label: "Next week", Bars: 5}
	noise, err := TrainDir(t.Context(), PoolEquity, week, universe(12, 3000, false, 9), DefaultDirConfig())
	if err != nil {
		t.Fatal(err)
	}
	nv := noise.Validation
	t.Logf("noise: acc=%.3f bss=%.4f auc=%.3f p=%.3f", nv.Accuracy, nv.BrierSkill, nv.AUC, nv.PValue)
	if nv.BrierSkill > 0.005 && nv.PValue < 0.01 {
		t.Fatalf("pooled direction claims an edge on noise: %+v", nv)
	}
	// Applying to a member asset gives out-of-sample scores only inside fold windows.
	u := universe(12, 3000, false, 9)
	a := u[0]
	mat := &features.Matrix{Dates: a.Dates, Close: a.Close, All: a.Raw}
	ap := ApplyDir(noise, "S00", market.ClassEquity, mat)
	covered := 0
	for t2, p := range ap.OOS {
		if !math.IsNaN(p) {
			covered++
			if a.Dates[t2] < noise.Folds[0].From {
				t.Fatalf("OOS score before first test window at %s", a.Dates[t2])
			}
		}
	}
	if covered == 0 || math.IsNaN(ap.Live) || !ap.InSample {
		t.Fatalf("apply failed: covered=%d live=%v inSample=%v", covered, ap.Live, ap.InSample)
	}
}

func TestRollingZ(t *testing.T) {
	x := make([]float64, 300)
	for i := range x {
		x[i] = float64(i % 10)
	}
	x[5] = math.NaN()
	z := rollingZ(x, 100, 20)
	if !math.IsNaN(z[5]) || math.IsNaN(z[250]) || math.Abs(z[250]) > 3 {
		t.Fatalf("rollingZ wrong: z5=%v z250=%v", z[5], z[250])
	}
}

// A rising market where assets differ only in beta: a raw "beat the median"
// model would happily pick the high-beta names. Beta-neutral labels must not
// call that skill.
func TestBetaIsNotAlpha(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 7))
	var dates []string
	d := time.Now().UTC()
	for len(dates) < 3200 {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			dates = append(dates, d.Format("2006-01-02"))
		}
		d = d.AddDate(0, 0, -1)
	}
	for i, j := 0, len(dates)-1; i < j; i, j = i+1, j-1 {
		dates[i], dates[j] = dates[j], dates[i]
	}
	mkt := make([]float64, len(dates))
	for i := range mkt {
		mkt[i] = 0.0008 + 0.01*rng.NormFloat64() // strong bull market
	}
	var assets []*Asset
	for a := 0; a < 16; a++ {
		beta := 0.4 + 0.12*float64(a)
		s := &market.Series{Meta: market.Meta{Symbol: fmt.Sprintf("B%02d", a), Class: market.ClassEquity}}
		p := 100.0
		for i, dt := range dates {
			o := p
			p *= math.Exp(beta*mkt[i] + 0.012*rng.NormFloat64())
			s.Bars = append(s.Bars, market.Bar{Date: dt, Open: o, High: math.Max(o, p) * 1.002, Low: math.Min(o, p) * 0.998, Close: p, Volume: 1e6})
		}
		assets = append(assets, FromMatrix(s.Meta.Symbol, s.Meta.Symbol, market.ClassEquity, features.Build(features.Inputs{Asset: s})))
	}
	m, err := TrainRank(t.Context(), "beta", month, assets, DefaultDirConfig())
	if err != nil {
		t.Fatal(err)
	}
	v := m.Validation
	t.Logf("beta-only: IC=%.3f t=%.2f topExcess=%.4f topAlpha=%.4f topBeta=%.2f status=%s", v.MeanIC, v.ICTStat, v.TopExcess, v.TopAlpha, v.TopBeta, v.Status)
	if v.Status == "validated" {
		t.Fatal("picking high-beta names in a bull market must not count as a validated edge")
	}
}

func TestMembershipFilter(t *testing.T) {
	a := &Asset{Member: [][2]string{{"2020-01-01", "2020-12-31"}, {"2023-01-01", ""}}}
	for date, want := range map[string]bool{"2019-06-01": false, "2020-06-01": true, "2021-06-01": false, "2024-06-01": true} {
		if a.IsMember(date) != want {
			t.Errorf("IsMember(%s) = %v", date, !want)
		}
	}
}

// Assets listed on different days are sampled on different days of the same
// overlapping month; that must not multiply the independent sample size.
func TestDirectionEffectiveSampleIgnoresSamplingPhase(t *testing.T) {
	assets := universe(4, 3200, false, 21)
	for i, a := range assets {
		assets[i] = &Asset{Symbol: a.Symbol, Class: a.Class, Dates: a.Dates[i:], Close: a.Close[i:], Raw: map[string][]float64{}, Z: map[string][]float64{}}
		for k, v := range a.Z {
			assets[i].Z[k] = v[i:]
		}
	}
	m, err := TrainDir(t.Context(), PoolEquity, month, assets, DefaultDirConfig())
	if err != nil {
		t.Fatal(err)
	}
	days := 0
	for _, d := range assets[0].Dates {
		if d >= m.TestFrom && d <= m.TestTo {
			days++
		}
	}
	if got, limit := m.Validation.NEffective, days/month.Bars; got > limit {
		t.Errorf("%d independent months claimed in %d trading days (at most %d fit)", got, days, limit)
	}
}

func TestRankRebalancesDoNotOverlap(t *testing.T) {
	for _, bars := range []int{1, 5, 7, 21, 30} {
		if s := rankStride(bars); s < 1 || bars%s != 0 {
			t.Errorf("horizon %d: stride %d does not divide it", bars, s)
		}
	}
	m, err := TrainRank(t.Context(), "test", month, universe(12, 3000, false, 5), DefaultDirConfig())
	if err != nil {
		t.Fatal(err)
	}
	from, _ := time.Parse("2006-01-02", m.Validation.Strategy.Dates[0])
	to, _ := time.Parse("2006-01-02", m.Validation.Strategy.Dates[len(m.Validation.Strategy.Dates)-1])
	weekdays := to.Sub(from).Hours() / 24 * 5 / 7
	if gap := weekdays / float64(m.Validation.Periods-1); gap < 20.8 {
		t.Errorf("21-bar holdings are rebalanced every %.1f bars, so they overlap", gap)
	}
}

func TestTrainingStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	assets := universe(12, 2600, false, 3)
	if _, err := TrainDir(ctx, PoolEquity, month, assets, DefaultDirConfig()); !errors.Is(err, context.Canceled) {
		t.Errorf("TrainDir after cancel: %v", err)
	}
	if _, err := TrainRank(ctx, "test", month, assets, DefaultDirConfig()); !errors.Is(err, context.Canceled) {
		t.Errorf("TrainRank after cancel: %v", err)
	}
}

// Asset order decides row order, and with it the boosted trees' row sampling.
func TestMemberOrderIsStable(t *testing.T) {
	m := Membership{}
	for i := 0; i < 200; i++ {
		m[fmt.Sprintf("T%03d", i)] = [][2]string{{"2000-01-01", ""}}
	}
	if s := m.SymbolsSince("2010-01-01"); len(s) != 200 || !slices.IsSorted(s) {
		t.Error("members must come back in a fixed order")
	}
}

func TestFromMatrixLeavesMatrixAlone(t *testing.T) {
	mat := &features.Matrix{Dates: []string{"2026-01-02"}, Close: []float64{1}, All: map[string][]float64{"mom_12_1": {0.1}, "vol_21": {0.2}}}
	a := FromMatrix("X", "X", market.ClassEquity, mat)
	if _, ok := mat.All["mom_vol"]; ok || a.Raw["mom_vol"][0] != 0.5 {
		t.Errorf("caller's matrix changed: %v; asset %v", mat.All, a.Raw["mom_vol"])
	}
}

// A replay may only credit the model with results known on its date.
func TestSkilledAsOfUsesOnlyKnownOutcomes(t *testing.T) {
	good, bad := &model.Metrics{BrierSkill: 0.01, PValue: 0.01}, &model.Metrics{BrierSkill: -0.01, PValue: 0.6}
	m := &DirModel{Validation: *good, Folds: []Fold{
		{To: "2020-12-31", KnownBy: "2021-02-01", Record: bad},
		{To: "2021-12-31", KnownBy: "2022-02-01", Record: good}}}
	for date, want := range map[string]bool{"2020-06-01": false, "2021-06-01": false, "2022-01-31": false, "2022-02-01": true} {
		if m.SkilledAsOf(date) != want {
			t.Errorf("SkilledAsOf(%s) = %v", date, !want)
		}
	}
	old := &DirModel{Validation: *good, Folds: []Fold{{To: "2020-12-31"}}}
	if old.SkilledAsOf("2026-01-01") || !old.Skilled() {
		t.Error("a model saved without records must be unproven in replays and unchanged live")
	}

	// A trained model: each record covers exactly the forecasts up to its fold,
	// and its outcomes were all in by KnownBy.
	tr, err := TrainDir(t.Context(), PoolEquity, month, universe(4, 3000, false, 31), DefaultDirConfig())
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for i, f := range tr.Folds {
		if f.Record == nil || f.Record.N <= n || f.KnownBy <= f.To {
			t.Fatalf("fold %d (to %s): known by %q, record %+v", i, f.To, f.KnownBy, f.Record)
		}
		n = f.Record.N
	}
	if *tr.Folds[len(tr.Folds)-1].Record != tr.Validation {
		t.Error("the last record should equal the full validation")
	}
}

type savedModels map[string][][]byte

func (s savedModels) SaveModel(context.Context, string, string, time.Time, any) error { return nil }
func (s savedModels) LoadModels(context.Context) (map[string][][]byte, error)         { return s, nil }

// Crypto inputs were once measured over shorter windows. Weights learned on
// those must not be applied to today's inputs; stock inputs never changed.
func TestOldCryptoDirectionModelIsNotUsed(t *testing.T) {
	saved := savedModels{"dir": {[]byte(`{"pool":"crypto","horizon":"1d"}`), []byte(`{"pool":"crypto","horizon":"1w","windows":1}`), []byte(`{"pool":"equity","horizon":"1d"}`)}}
	tr := NewTrainer(nil, saved, nil, slog.New(slog.DiscardHandler))
	if tr.DirFor(market.ClassCrypto, "1d") != nil || tr.DirFor(market.ClassCrypto, "1w") == nil || tr.DirFor(market.ClassEquity, "1d") == nil {
		t.Errorf("loaded %v", tr.DirSummaries())
	}
}

// A status given by older, easier rules must not show as passed until the model
// has been tested again, and that shouldn't wait for the monthly training.
func TestModelsJudgedByOlderRulesAreLeftOut(t *testing.T) {
	was := `{"universe":"crypto","horizon":"1w","validation":{"status":"validated"}}`
	now := fmt.Sprintf(`{"universe":"crypto","horizon":"1m","live":[{"symbol":"BTC-USD"}],"validation":{"status":"weak","rules":%d}}`, rankRules)
	dir := []byte(`{"pool":"equity","horizon":"1d","trainedAt":"` + time.Now().Format(time.RFC3339) + `"}`)
	tr := NewTrainer(nil, savedModels{"dir": {dir}, "rank": {[]byte(was), []byte(now)}, "warn": {[]byte(`{"pool":"equity","horizon":"1d"}`)}}, nil, slog.New(slog.DiscardHandler))
	if r := tr.Rankings(); len(r) != 1 || r[0].Horizon != "1m" {
		t.Errorf("rankings loaded: %+v", r)
	}
	if len(tr.Warnings()) != 0 || tr.Age() < 24*365*time.Hour {
		t.Errorf("%d warning models, age %v: they should be trained again at once", len(tr.Warnings()), tr.Age())
	}
	if r := tr.RanksFor("BTC-USD"); len(r) != 1 || !r[0].Current() {
		t.Errorf("its place: %+v", r)
	}
	if tr = NewTrainer(nil, savedModels{"dir": {dir}, "rank": {[]byte(now)}}, nil, slog.New(slog.DiscardHandler)); tr.Age() > time.Hour {
		t.Errorf("nothing is outdated, yet age %v", tr.Age())
	}
}
