package engine

import (
	"fmt"
	"math"
	"strings"

	"github.com/sodiq/financial-market/backend/internal/features"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/model"
	"github.com/sodiq/financial-market/backend/internal/vol"
)

const (
	rangeAim  = 0.80 // the range runs from the 10th percentile to the 90th
	tooWide   = 4    // top ÷ bottom: from half today's price to double says nothing
	fewEnough = 100  // separate periods below which the uncertainty is spelled out
)

// RangeView is the record of the price range over one horizon: of the same
// steps that made the range shown, repeated for every earlier day with only
// what was known then.
type RangeView struct {
	vol.Record
	Shown      bool    `json:"shown"`      // false: returnRange and priceTargets are empty, and Note says why
	Tested     bool    `json:"tested"`     // enough separate periods to trust the record
	Aim        float64 `json:"aim"`        // share of outcomes it should hold
	ReportDays bool    `json:"reportDays"` // the record is of days with an earnings report inside the horizon, like today
	Note       string  `json:"note"`       // the record in plain words

	// What the page may say of this range: how often such ranges held, and how
	// often the price ended below the top edge and above the bottom one. They are
	// the record's, or what recent reports gave when that is lower.
	Often     float64 `json:"often"`
	HighHolds float64 `json:"highHolds"`
	LowHolds  float64 `json:"lowHolds"`
}

// sinceReports is how ranges with a report inside held on every report since
// 2022: the lower of the 53 shares of the public record and over 550 other large US
// shares (rangecheck warnings, 1 Jan 2027). One company's own reports are few and
// mostly older, and reactions have grown, so its record may not say better.
var sinceReports = map[string]struct{ held, below float64 }{
	"1d": {0.740, 0.135}, "1w": {0.754, 0.124}, "1m": {0.758, 0.116},
}

// sinceWarnings is the same for a day ahead with a warning on and no report
// inside, since 2023: the lower of the pool's figure and the other shares'.
var sinceWarnings = struct{ held, below float64 }{0.817, 0.092}

// warnWidens reports whether this forecast's chance of a big move widens its
// range, whether or not it is given as a warning. Only
// shares and funds a day ahead held too seldom without it. A week and a month
// ahead, and for coins and commodities, they held about as often as they should.
func warnWidens(hf *HorizonForecast, class market.AssetClass) bool {
	return hf.Key == "1d" && hf.Size != nil && (hf.Size.Bigger || hf.Size.Doubted) && (class == market.ClassEquity || class == market.ClassETF)
}

// VolView is how much the price is expected to swing over one horizon.
type VolView struct {
	vol.Outlook
	Over float64 `json:"over"` // expected σ of the log return over the whole horizon, with any report
	Note string  `json:"note"`
}

func barsOf(ser *market.Series) vol.Bars {
	b := vol.Bars{}
	for _, x := range ser.Bars {
		b.Dates = append(b.Dates, x.Date)
		b.Open, b.High = append(b.Open, x.Open), append(b.High, x.High)
		b.Low, b.Close = append(b.Low, x.Low), append(b.Close, x.Close)
	}
	return b
}

func rangeFor(b vol.Bars, h market.Horizon, class market.AssetClass, info EarningsInfo) *vol.Range {
	reacts := info.reacts
	if info.Next != nil && info.Next.BarsAway > 0 { // an estimated date widens too: too wide is the safer mistake
		last := len(b.Close) - 1
		reacts = append(reacts[:len(reacts):len(reacts)], vol.Reaction{Before: last, After: last + info.Next.BarsAway})
	}
	return vol.RangeFor(b, h.Bars, int(market.BarsPerYear(class)), reacts, vol.InUse)
}

// applyRange puts the range, its record and everything read off the same
// distribution into the forecast.
func applyRange(hf *HorizonForecast, price float64, r *vol.Range) {
	hf.PriceTargets, hf.ReturnRange = map[string]float64{}, map[string]float64{}
	if r == nil {
		hf.Range = &RangeView{Aim: rangeAim, Note: "There isn't enough price history for a range yet."}
		return
	}
	hf.Vol = &VolView{Outlook: r.Outlook, Over: r.Sigma, Note: volNote(r.Outlook)}
	hf.Range = viewRange(hf.Key, r)
	if !hf.Range.Shown {
		return
	}
	hf.ExpectedReturn = r.Mean
	for k, q := range r.Quantiles {
		hf.PriceTargets[k] = price * math.Exp(q)
		hf.ReturnRange[k] = math.Expm1(q)
	}
}

// viewRange decides whether a range may be shown and words its record. It has
// to have been tested on enough separate periods, to have held about as often
// as it says, and to be narrow enough to mean something.
func viewRange(key string, r *vol.Range) *RangeView {
	v := &RangeView{Record: r.Record, Aim: rangeAim}
	if r.Reports != nil && r.Reports.Separate >= model.MinPeriods {
		v.Record, v.ReportDays = *r.Reports, true
	}
	v.Tested = v.Separate >= model.MinPeriods
	unit := strings.TrimPrefix(ahead[key], "a ")
	off := math.Abs(v.Held - rangeAim)
	lo, hi := r.Quantiles["p10"], r.Quantiles["p90"]
	switch {
	case v.N == 0:
		v.Note = fmt.Sprintf("We don't show a price range a %s ahead: there isn't enough price history to test one on.", unit)
	case !v.Tested:
		v.Note = fmt.Sprintf("We don't show a price range a %s ahead: it could only be tested on %s, and we want at least %d.", unit, separate(v.Separate, unit), model.MinPeriods)
	case off > 0.12 || off > 0.05 && (v.HeldHigh < rangeAim || v.HeldLow > rangeAim):
		v.Note = fmt.Sprintf("We don't show a price range a %s ahead: in testing since %s it held %.0f%% of the time, too far from the 80%% we aim for.", unit, v.From[:4], 100*v.Held)
	case hi-lo > math.Log(tooWide):
		v.Note = fmt.Sprintf("We don't show a price range a %s ahead: it would run from %s to %s, too wide to be any use.", unit, move(lo), move(hi))
	default:
		v.Shown = true
		v.Often, v.HighHolds, v.LowHolds = v.Held, v.Held+v.Below, 1-v.Below
		recent, reported := sinceReports[key]
		if v.ReportDays && reported {
			v.Often = min(v.Often, recent.held)
			v.HighHolds, v.LowHolds = min(v.HighHolds, recent.held+recent.below), min(v.LowHolds, 1-recent.below)
		}
		v.Note = heldNote(v, unit)
		if v.ReportDays && reported && v.Held > recent.held+0.01 {
			v.Note += fmt.Sprintf(" Across all the US shares we tested, since 2022, it was %.0f%%.", 100*recent.held)
		}
		if r.Warned > 1 { // the record above is of ranges without this widening
			w := sinceWarnings
			v.Often, v.HighHolds, v.LowHolds = min(v.Often, w.held), min(v.HighHolds, w.held+w.below), min(v.LowHolds, 1-w.below)
			v.Note += fmt.Sprintf(" A big move is likelier than usual here, so this one is %.0f%% wider. On days like that, ranges widened this way held %.0f%% of the time since 2023.", 100*(r.Warned-1), 100*w.held)
		}
	}
	return v
}

// howOften words the share of ranges that held, to the nearest claim a person
// would make. The words follow the record, not the 80% aimed for.
func howOften(held float64) string {
	switch {
	case held < 0.725:
		return "about 7 times in 10"
	case held < 0.775:
		return "about 3 times in 4"
	case held < 0.85:
		return "8 times in 10"
	case held < 0.95:
		return "about 9 times in 10"
	}
	return "more than 9 times in 10"
}

func heldNote(v *RangeView, unit string) string {
	s := fmt.Sprintf("Made the same way on every day since %s, ranges like this held %.0f%% of the time. We aim for 80%%.", v.From[:4], 100*v.Held)
	if v.ReportDays {
		s = fmt.Sprintf("When an earnings report was due, like now, ranges made this way held %.0f%% of the time since %s. We aim for 80%%.", 100*v.Held, v.From[:4])
	}
	if v.Separate < fewEnough {
		of := separate(v.Separate, unit)
		if v.ReportDays {
			of = fmt.Sprintf("%d reports", v.Separate)
		}
		s += fmt.Sprintf(" That rests on only %s, so the true figure could be anywhere from %.0f%% to %.0f%%.", of, 100*v.HeldLow, 100*v.HeldHigh)
	}
	return s
}

func separate(n int, unit string) string {
	if n == 1 {
		return "one separate " + unit
	}
	return fmt.Sprintf("%d separate %ss", n, unit)
}

// move says how far a log return is from today's price.
func move(q float64) string {
	if q < 0 {
		return fmt.Sprintf("%.0f%% below today's price", -100*math.Expm1(q))
	}
	return fmt.Sprintf("%.0f%% above it", 100*math.Expm1(q))
}

func volNote(o vol.Outlook) string {
	s := fmt.Sprintf("Expect days of about ±%.1f%%. Over the past three months they were ±%.1f%%, and over the whole history ±%.1f%%.", 100*o.Daily, 100*o.NaiveDaily, 100*o.LongRunDaily)
	switch {
	case o.Loss == 0:
	case o.Loss < o.NaiveLoss:
		s += " In testing, this forecast of the swings was closer than going by the past three months."
	default:
		s += " In testing, this forecast of the swings was no closer than going by the past three months."
	}
	return s
}

// riskPlan reads a poor case, a good case and a position size off the range
// shown. The two cases are matched: one outcome in ten ends below the first,
// one in ten above the second. No ratio of the two is given. With matched odds
// it says little, and with unmatched ones it flatters whichever is likelier.
//
// Sizing is quarter-Kelly, capped at 20% of capital, and zero unless the
// signal is a BUY (which needs a proven model).
func riskPlan(price float64, hf *HorizonForecast, r *vol.Range) RiskPlan {
	var rp RiskPlan
	if r == nil || !hf.Range.Shown {
		rp.Note = "Without a price range we can trust, there are no poor-case and good-case prices, and no position size."
		return rp
	}
	if q := r.Quantiles["p10"]; q < 0 {
		rp.StopLoss = price * math.Exp(q)
		rp.OnePctSize = math.Min(1, 0.01/-math.Expm1(q))
	}
	if q := r.Quantiles["p90"]; q > 0 {
		rp.TakeProfit = price * math.Exp(q)
	}
	if r.Gain > 0 && r.Loss > 0 {
		rp.KellyFraction = hf.PUp/r.Loss - (1-hf.PUp)/r.Gain
	}
	if strings.Contains(hf.Signal, "BUY") && rp.KellyFraction > 0 {
		rp.SuggestedSize = math.Min(0.20, rp.KellyFraction/4)
		rp.Note = "The quarter-Kelly figure comes from the average gain and loss in the forecast range shown, capped at 20% of capital. It is a textbook sum, not a recommendation. Full Kelly is shown for comparison only: it is far too aggressive when the inputs are estimates."
	} else {
		rp.Note = "No quarter-Kelly figure is given: that needs a proven lean up and a positive result."
	}
	if rp.StopLoss == 0 {
		rp.Note += " No poor-case price is given: even the poor outcomes in the forecast range are above today's price."
	}
	if rp.TakeProfit == 0 {
		rp.Note += " No good-case price is given: even the good outcomes in the forecast range are below today's price."
	}
	return rp
}

// tooShort explains why a horizon has no forecast yet, in years of prices.
func tooShort(h market.Horizon, class market.AssetClass, mat *features.Matrix, cfg model.Config) string {
	need, have, year := mat.Start+model.RowsNeeded(h.Bars, cfg)+h.Bars, len(mat.Close), market.BarsPerYear(class)
	days := "trading days"
	if class == market.ClassCrypto {
		days = "days"
	}
	return fmt.Sprintf("Not enough price history. A forecast %s needs about %.1f years of prices (%s %s) to learn from and be tested on, and this has %.1f years (%s) so far.",
		ahead[h.Key]+" ahead", float64(need)/year, whole(need), days, float64(have)/year, whole(have))
}
