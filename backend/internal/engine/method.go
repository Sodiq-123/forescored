package engine

import (
	"fmt"
	"math"
	"strings"
)

// Method numbers the rules forecasts are made by, and is saved with each one.
// The track record scores every method on its own, so a change of rules can't
// hide what came before it. Raise it whenever forecasts would come out
// differently from the same prices, and describe the change in DECISIONS.md.
//
//	1: until 28 Dec 2026. News moved the chance of a rise, and weak evidence
//	   could show a lean.
//	2: news no longer moves it, only a tested model calls up or down, and each
//	   forecast also says whether the move should be bigger than usual.
const Method = 2

// SizeView is the forecast of how far the price will move, whichever way.
type SizeView struct {
	Usual    float64 `json:"usual"`   // the asset's middle move over this horizon in the past year (absolute log return)
	PBigger  float64 `json:"pBigger"` // chance of a bigger move than that
	Base     float64 `json:"base"`    // what a guess that ignores current conditions would say
	Tested   bool    `json:"tested"`  // the model beat guessing, so PBigger may be used
	Bigger   bool    `json:"bigger"`  // the app says to expect a bigger move than usual
	Right    float64 `json:"right"`   // how often it was right in testing
	Guess    float64 `json:"guess"`   // how often guessing was right on the same moves
	N        int     `json:"n"`
	Assets   int     `json:"assets"`
	TestFrom string  `json:"testFrom"`
	TestTo   string  `json:"testTo"`
}

// biggerBy is how far the chance of a bigger move must stand above its usual
// before the app says to expect one.
const biggerBy = 0.10

// SaysBigger reports whether a size forecast is worth stating: the model beat
// guessing in testing, and its chance p is well above the usual one, base.
func SaysBigger(p, base float64, tested bool) bool { return tested && p-base >= biggerBy-1e-9 }

// Called reports whether a signal is a call that the price will rise or fall.
func Called(signal string) bool {
	return strings.Contains(signal, "BUY") || strings.Contains(signal, "SELL")
}

// sizeView forecasts the size of the move, or returns nil without a model or
// enough history.
func (e *Engine) sizeView(p *pending, hf *HorizonForecast) *SizeView {
	if e.Pooled == nil || p.opt.AsOf != "" { // the model has seen what followed a past day
		return nil
	}
	m := e.Pooled.SizeFor(p.mat.Class, hf.Key)
	if m == nil {
		return nil
	}
	pb, guess, usual, ok := m.Forecast(p.mat.Close, p.mat.Class)
	if !ok {
		return nil
	}
	v := m.Validation
	return &SizeView{Usual: usual, PBigger: pb, Base: guess, Tested: m.Skilled(), Bigger: SaysBigger(pb, guess, m.Skilled()), Right: v.Accuracy, Guess: v.BaseAccuracy,
		N: v.N, Assets: m.Assets, TestFrom: m.TestFrom, TestTo: m.TestTo}
}

func sizeLine(s *SizeView) string {
	usual := pctu(math.Expm1(s.Usual))
	if !s.Tested {
		return fmt.Sprintf("Size of the move: about ±%s is usual for this asset over this stretch. The model that forecasts whether it will be bigger hasn't beaten guessing here (right %s against %s), so it makes no call.", usual, pctu(s.Right), pctu(s.Guess))
	}
	return fmt.Sprintf("Size of the move: %s chance it is bigger than the usual ±%s, up or down. In testing since %s, on %d assets, this model was right %s of the time against %s for guessing.", pctu(s.PBigger), usual, s.TestFrom, s.Assets, pctu(s.Right), pctu(s.Guess))
}
