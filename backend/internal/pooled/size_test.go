package pooled

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/market"
)

// moves builds assets whose daily changes have a constant size, or, with
// spells set, calm and rough stretches.
func moves(n, bars int, spells bool) []*Asset {
	rng := rand.New(rand.NewPCG(3, 9))
	var out []*Asset
	for i := range n {
		a := &Asset{Symbol: fmt.Sprintf("S%02d", i), Class: market.ClassEquity}
		p, lv := 100.0, 0.0
		for d := range bars {
			if spells {
				lv = 0.97*lv + 0.12*rng.NormFloat64()
			}
			p *= math.Exp(0.012 * math.Exp(lv) * rng.NormFloat64())
			a.Dates = append(a.Dates, time.Now().UTC().AddDate(0, 0, d-bars).Format(time.DateOnly))
			a.Close = append(a.Close, p)
		}
		out = append(out, a)
	}
	return out
}

func TestSizeModel(t *testing.T) {
	day := market.Horizon{Key: "1d", Bars: 1}
	steady, err := TrainSize(t.Context(), PoolEquity, day, moves(10, 3000, false), DefaultDirConfig())
	if err != nil {
		t.Fatal(err)
	}
	if steady.Skilled() {
		t.Errorf("claims an edge where every day is alike: %+v", steady.Validation)
	}
	u := moves(10, 3000, true)
	m, err := TrainSize(t.Context(), PoolEquity, day, u, DefaultDirConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !m.Skilled() || m.Validation.Accuracy < 0.55 {
		t.Errorf("missed calm and rough spells: %+v", m.Validation)
	}
	p, guess, usual, ok := m.Forecast(u[0].Close, market.ClassEquity)
	if !ok || !(p > 0 && p < 1) || !(guess > 0 && guess < 1) || !(usual > 0) {
		t.Errorf("forecast: %v %v %v %v", p, guess, usual, ok)
	}
	if _, _, _, ok := m.Forecast(u[0].Close[:200], market.ClassEquity); ok {
		t.Error("200 days is too short a history")
	}
}

// What came after a day must not change its inputs.
func TestSizeInputsUseThePastOnly(t *testing.T) {
	c := moves(1, 600, true)[0].Close
	x, usual, ok := newSizeInputs(c, 5, 252).at(400)
	y, usual2, ok2 := newSizeInputs(c[:401], 5, 252).at(400)
	if !ok || !ok2 || usual != usual2 || fmt.Sprint(x) != fmt.Sprint(y) {
		t.Errorf("%v %v against %v %v", x, usual, y, usual2)
	}
}
