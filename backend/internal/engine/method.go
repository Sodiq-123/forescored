package engine

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/pooled"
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
//	3: from 31 Dec 2026. A model counts as tested only when its result stands
//	   with every asset's tests counted, price ranges come from all past days
//	   and are shown only where they held in testing, and the size-of-move and
//	   ranking models are stricter.
const Method = 3

// SizeView is the forecast of how far the price will move, whichever way.
type SizeView struct {
	Usual  float64 `json:"usual"`  // the asset's middle move over this horizon in the past year (absolute log return)
	Tested bool    `json:"tested"` // the model beat its rivals on this kind of asset, so the chance may be used
	Bigger bool    `json:"bigger"` // the app says to expect a bigger move than usual

	// Doubted: the chance is high enough for a warning, but ones like it came
	// true too seldom in testing to give it. The range still allows for it.
	Doubted bool `json:"doubted,omitempty"`

	// Unchecked: we couldn't check for an earnings report.
	Unchecked bool `json:"unchecked,omitempty"`

	// The chance of a big move, one larger than four in five of the past year's.
	// Limit is 0 in forecasts by methods 1 and 2, which gave PBigger instead.
	Limit  float64            `json:"limit,omitempty"` // absolute log return
	PBig   float64            `json:"pBig,omitempty"`
	Record *pooled.WarnRecord `json:"record,omitempty"` // how the model did in testing
	Like   *pooled.WarnBand   `json:"like,omitempty"`   // what followed warnings about as strong as this one; nil when it isn't one

	PBigger  float64 `json:"pBigger,omitempty"` // chance of a bigger move than Usual
	Base     float64 `json:"base,omitempty"`    // what a guess that ignores current conditions would say
	Right    float64 `json:"right,omitempty"`   // how often it was right in testing
	Guess    float64 `json:"guess,omitempty"`   // how often guessing was right on the same moves
	N        int     `json:"n,omitempty"`
	Assets   int     `json:"assets,omitempty"`
	TestFrom string  `json:"testFrom,omitempty"`
	TestTo   string  `json:"testTo,omitempty"`
}

// biggerBy is how far the chance of a bigger move had to stand above its usual
// under method 2.
const biggerBy = 0.10

// SaysBigger reports whether the app says to expect a bigger move than usual.
func (s *SizeView) SaysBigger() bool {
	switch {
	case s == nil || !s.Tested:
		return false
	case s.Limit > 0:
		return s.PBig >= pooled.WarnAt
	}
	return s.PBigger-s.Base >= biggerBy-1e-9
}

// TrackRecord says how often warnings about as strong as this one came true, or
// "" when it isn't one.
func (s *SizeView) TrackRecord() string {
	if !s.Bigger || s.Like == nil {
		return ""
	}
	kind := ""
	if r := s.Like.Report; r != nil {
		probably := ""
		if s.Unchecked {
			probably = " probably"
		}
		kind = map[bool]string{true: ", with an earnings report" + probably + " due,", false: ", with" + probably + " no earnings report due,"}[*r]
	}
	on := ""
	if s.Like.Outside {
		on = " on other large US shares"
	}
	return fmt.Sprintf(" In testing, warnings about this strong%s%s came true %.0f%% of the time.", on, kind, 100*s.Like.Follows)
}

// Chance is the chance of a big move in words. One just short of a warning
// isn't rounded up to the 30% that would be one.
func (s *SizeView) Chance() string {
	if s.PBig < pooled.WarnAt && s.PBig >= pooled.WarnAt-0.005 {
		return fmt.Sprintf("%.1f%%", math.Floor(1000*s.PBig)/10)
	}
	return fmt.Sprintf("%.0f%%", 100*s.PBig)
}

// Caveat says what an unchecked earnings date means for this forecast.
const Caveat = " We couldn't confirm the date of its next earnings report, which can bring a big move."

// Called reports whether a signal is a call that the price will rise or fall.
func Called(signal string) bool {
	return strings.Contains(signal, "BUY") || strings.Contains(signal, "SELL")
}

// warnInput gathers what the big-move warnings read, or returns nil without it.
func (e *Engine) warnInput(ctx context.Context, p *pending) *pooled.WarnInput {
	if e.Pooled == nil || len(e.Pooled.Warnings()) == 0 || p.opt.AsOf != "" { // the models have seen what followed a past day
		return nil
	}
	mkt, err := e.WarnMarket(ctx)
	if err != nil {
		p.rep.Warnings = append(p.rep.Warnings, "Market-wide volatility couldn't be loaded, so there is no forecast of how big a move to expect.")
		e.Log.Warn("big-move warnings unavailable", "symbol", p.rep.Symbol, "err", err)
		return nil
	}
	meta := p.ser.Meta
	meta.Class = p.mat.Class
	return &pooled.WarnInput{Meta: meta, Bars: p.ser.Bars, Reports: withNext(e.ReportDates(ctx, p.rep.Symbol), p.rep.Earnings.Next), Market: mkt}
}

// withNext adds the next report to the dates on record, which lack an estimated one.
func withNext(dates []string, next *EarningsNext) []string {
	if next == nil {
		return dates
	}
	if i, found := slices.BinarySearch(dates, next.Date); !found {
		return slices.Insert(dates, i, next.Date)
	}
	return dates
}

// WarnMarket loads the market-wide series the big-move warnings read.
func (e *Engine) WarnMarket(ctx context.Context) (map[string]*market.Series, error) {
	out := map[string]*market.Series{}
	for _, sym := range pooled.WarnSymbols {
		s, err := e.Market.Series(ctx, sym, false)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", sym, err)
		}
		out[sym] = s
	}
	return out, nil
}

// ReportDates returns a symbol's earnings dates, past and scheduled, oldest first.
func (e *Engine) ReportDates(ctx context.Context, symbol string) []string {
	if e.Earnings == nil {
		return nil
	}
	evs, _ := e.Earnings.Events(ctx, symbol)
	var out []string
	for _, ev := range evs {
		out = append(out, ev.Date)
	}
	return out
}

const retesting = "The model behind our warnings is being tested again, so there is none here for now."

// sizeView forecasts the size of the move. When there is no call it says why,
// and the forecast is nil without a model or enough history.
func (e *Engine) sizeView(in *pooled.WarnInput, hf *HorizonForecast) (s *SizeView, why string) {
	switch {
	case hf.Bars >= 252:
		return nil, "We don't forecast the size of a year's move."
	case e.Pooled == nil || len(e.Pooled.Warnings()) == 0:
		return nil, retesting
	case in == nil:
		return nil, "We couldn't work out a chance of a big move this time." // begin or warnInput warned why
	}
	m := e.Pooled.WarnFor(in.Meta.Class, hf.Key)
	if m == nil {
		return nil, retesting
	}
	f, ok := m.Forecast(*in)
	if !ok {
		return nil, "There isn't enough price history here to say what a big move is. It takes over a year."
	}
	s = &SizeView{Usual: f.Usual, Limit: f.Limit, PBig: f.P, Record: f.Record}
	s.Tested, why = m.Covers(in.Meta, in.Bars)
	if !m.Shipped() {
		s.Tested, why = false, "Nothing we tried has passed its test here, so we make no call."
	}
	if !s.SaysBigger() {
		return s, why
	}
	if why = doubt(f.Like); why != "" {
		s.Tested, s.Doubted = false, true
		return s, why
	}
	s.Bigger, s.Like = true, f.Like
	return s, ""
}

// doubt says why a warning isn't given although its chance is high enough, or
// "". We warn of moves that are at least 30% likely, so warnings as strong as
// this one must have come true that often on assets like it.
func doubt(like *pooled.WarnBand) string {
	if like == nil || like.N == 0 {
		return "We haven't tested enough warnings on assets like this one, so we make no call."
	}
	if follows := math.Round(100 * like.Follows); follows < 100*pooled.WarnAt {
		on := ""
		if like.Outside {
			on = " on other large US shares"
		}
		return fmt.Sprintf("Our model sees signs of a big move, but when it saw signs like these%s, one followed only %.0f%% of the time. That is too seldom for a warning.", on, follows)
	}
	return ""
}

func sizeLine(hf *HorizonForecast) string {
	s := hf.Size
	if s == nil {
		return "Size of the move: " + hf.SizeNote
	}
	limit := pctu(math.Expm1(s.Limit))
	r := s.Record
	if !s.Tested {
		return fmt.Sprintf("Size of the move: over ±%s would be big for this asset over this stretch. %s", limit, hf.SizeNote)
	}
	said := " That is too close to usual for a warning."
	if s.Bigger {
		said = s.TrackRecord()
	}
	if s.Unchecked {
		said += Caveat
	}
	return fmt.Sprintf("Size of the move: %s chance of a big one, over ±%s up or down. Normally it is %.0f%%.%s", s.Chance(), limit, 100*r.Normal, said)
}
