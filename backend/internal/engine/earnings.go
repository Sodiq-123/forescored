package engine

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/sodiq/financial-market/backend/internal/earnings"
	"github.com/sodiq/financial-market/backend/internal/features"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/model"
	"github.com/sodiq/financial-market/backend/internal/vol"
)

// EarningsInfo is everything the report says about earnings.
type EarningsInfo struct {
	Covered     bool           `json:"covered"`
	Note        string         `json:"note"`
	Next        *EarningsNext  `json:"next,omitempty"`
	History     []EarningsPast `json:"history"`
	Reactions   int            `json:"reactions"`
	AvgAbsMove  float64        `json:"avgAbsMove"` // mean |earnings-window return|
	RMSMove     float64        `json:"rmsMove"`
	NormalMove  float64        `json:"normalMove"`          // median one-bar |return| on ordinary days
	BeatRate    float64        `json:"beatRate"`            // share of reports with a positive EPS surprise
	DriftBeat   *float64       `json:"driftBeat,omitempty"` // avg 20-bar return after the reaction, beats
	DriftMiss   *float64       `json:"driftMiss,omitempty"`
	CoveredFrom string         `json:"coveredFrom,omitempty"`

	// CheckedTo is the last day up to which its reports are known. After it, no
	// report on record doesn't mean that none is due. "" when nothing ahead is known.
	CheckedTo string `json:"checkedTo,omitempty"`

	reacts  []vol.Reaction // of every past report
	company bool           // it reports earnings, whether or not we have its dates
}

type EarningsNext struct {
	Date        string   `json:"date"`
	Time        string   `json:"time"`
	BarsAway    int      `json:"barsAway"`
	EPSForecast *float64 `json:"epsForecast,omitempty"`

	// Estimated: nobody has confirmed the date lately. It is the one Nasdaq, or
	// Alpha Vantage if Planned, listed on the day ListedOn, or without that, the
	// date of last year's report.
	Estimated bool   `json:"estimated,omitempty"`
	ListedOn  string `json:"listedOn,omitempty"`
	Planned   bool   `json:"planned,omitempty"`
}

type EarningsPast struct {
	Date        string   `json:"date"`
	Time        string   `json:"time"`
	EPS         *float64 `json:"eps,omitempty"`
	Forecast    *float64 `json:"forecast,omitempty"`
	SurprisePct *float64 `json:"surprisePct,omitempty"`
	Reaction    float64  `json:"reaction"` // simple return over the reaction window
	Drift20     *float64 `json:"drift20,omitempty"`
}

// calendarDays is how far ahead the live earnings calendar is fetched. Replays
// see no further, or a replay of 2023 would announce next month's report.
const calendarDays = 45

func addDays(d string, n int) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

func ptr(x float64) *float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return nil
	}
	return &x
}

func buildEarnings(p *prepared, coveredFrom string) EarningsInfo {
	info := EarningsInfo{Covered: p.covered, CoveredFrom: coveredFrom, CheckedTo: p.checkedTo, History: []EarningsPast{}, company: p.class == market.ClassEquity}
	switch {
	case !p.covered:
		info.Note = "No earnings calendar for this instrument (only US-listed companies, including ADRs, are covered)."
		return info
	case coveredFrom == "":
		info.Note = "Earnings history is still downloading in the background; check back later."
	}
	m := p.mat
	dates, c := m.Dates, m.Close
	n := len(dates)
	today := time.Now().UTC().Format("2006-01-02")
	horizonEnd := addDays(today, calendarDays)
	if p.asOf != "" {
		horizonEnd = addDays(p.asOf, calendarDays)
	}
	var reacts, beatDrift, missDrift []float64
	var reported, beats int
	isReact := map[int]bool{}
	timed := make([]features.EarningsEvent, len(p.events))
	for i, ev := range p.events {
		timed[i] = features.EarningsEvent{Date: ev.Date, Time: ev.Time}
	}
	timed = features.SettleTimes(dates, c, timed)
	for i, ev := range p.events {
		b0, r, ok := features.ReactionBars(dates, timed[i])
		// Next is the first report the price hasn't reacted to yet. That can be
		// last night's: the coming bar still holds the jump, whether or not
		// the result is already out. (Live, a report due today also counts
		// until its result arrives.)
		if r >= n || (p.asOf == "" && ev.Date >= today && math.IsNaN(ev.EPS)) {
			if info.Next == nil && ev.Date <= horizonEnd {
				k := market.US.Between(dates[n-1], ev.Date)
				if timed[i].Time != "pre" {
					k++
				}
				info.Next = &EarningsNext{Date: ev.Date, Time: ev.Time, BarsAway: k, EPSForecast: ptr(ev.Forecast)}
				if ev.Stale {
					info.Next.Estimated, info.Next.ListedOn = true, ev.Listed
				}
			}
			continue
		}
		if !ok || ev.Stale { // a passed date nobody has confirmed isn't a report that happened
			continue
		}
		past := EarningsPast{Date: ev.Date, Time: ev.Time, EPS: ptr(ev.EPS), Forecast: ptr(ev.Forecast), SurprisePct: ptr(ev.SurprisePct), Reaction: c[r]/c[b0] - 1}
		for k := b0 + 1; k <= r; k++ {
			isReact[k] = true
		}
		reacts = append(reacts, math.Log(c[r]/c[b0]))
		info.reacts = append(info.reacts, vol.Reaction{Before: b0, After: r})
		if r+20 < n {
			d := c[r+20]/c[r] - 1
			past.Drift20 = &d
			if !math.IsNaN(ev.SurprisePct) {
				if ev.SurprisePct > 0 {
					beatDrift = append(beatDrift, d)
				} else if ev.SurprisePct < 0 {
					missDrift = append(missDrift, d)
				}
			}
		}
		if !math.IsNaN(ev.SurprisePct) {
			reported++
			if ev.SurprisePct > 0 {
				beats++
			}
		}
		info.History = append(info.History, past)
	}
	sort.Slice(info.History, func(i, j int) bool { return info.History[i].Date > info.History[j].Date })
	info.Reactions = len(reacts)
	if len(reacts) > 0 {
		var abs, sq float64
		for _, x := range reacts {
			abs += math.Abs(math.Exp(x) - 1)
			sq += x * x
		}
		info.AvgAbsMove = abs / float64(len(reacts))
		info.RMSMove = math.Sqrt(sq / float64(len(reacts)))
		var normal []float64
		for i := max(1, n-1500); i < n; i++ {
			if !isReact[i] {
				normal = append(normal, math.Abs(c[i]/c[i-1]-1))
			}
		}
		info.NormalMove = model.Quantile(normal, 0.5)
	}
	if reported > 0 {
		info.BeatRate = float64(beats) / float64(reported)
	}
	if len(beatDrift) >= 3 {
		info.DriftBeat = ptr(mean(beatDrift))
	}
	if len(missDrift) >= 3 {
		info.DriftMiss = ptr(mean(missDrift))
	}
	if len(info.History) > 12 {
		info.History = info.History[:12]
	}
	// A date listed this week beats one Nasdaq listed longer ago.
	if pl, last := p.planned, dates[n-1]; pl != nil && (info.Next == nil || info.Next.Estimated) && pl.Date > info.CheckedTo &&
		(pl.Date > last || pl.Date == last && pl.Time == "after") {
		k := market.US.Between(last, pl.Date)
		if at := features.SettleTimes(dates, c, append(timed, features.EarningsEvent{Date: pl.Date, Time: pl.Time})); at[len(timed)].Time != "pre" {
			k++
		}
		info.Next = &EarningsNext{Date: pl.Date, Time: pl.Time, BarsAway: k, Estimated: true, ListedOn: pl.Listed, Planned: true}
	}
	if info.Next == nil {
		if d := expectedReport(p.events, dates[n-1]); d > info.CheckedTo {
			k := market.US.Between(dates[n-1], d)
			if at := features.SettleTimes(dates, c, append(timed, features.EarningsEvent{Date: d})); at[len(timed)].Time != "pre" {
				k++
			}
			info.Next = &EarningsNext{Date: d, Time: "unknown", BarsAway: k, Estimated: true}
		}
	}
	if info.Note == "" && (info.Next == nil || info.Next.Estimated) {
		info.Note = "We couldn't check for upcoming reports."
		if info.CheckedTo != "" {
			info.Note = fmt.Sprintf("No report is listed up to %s.", longDay(info.CheckedTo))
		}
		info.Note += estimate(info.Next)
	}
	return info
}

// expectedReport estimates the next report's date from last year's, on the same
// weekday, or returns "". Of 53,000 reports since 2024, 94% had one to go by,
// which was right to the day for 40% and within a week for 91%.
func expectedReport(evs []earnings.Event, last string) string {
	latest := ""
	for _, ev := range evs {
		if ev.Date <= last {
			latest = ev.Date
		}
	}
	for _, ev := range evs {
		d := addDays(ev.Date, 364)
		if ev.Date > last || d < addDays(last, -14) || d < addDays(latest, 45) {
			continue // that quarter's report is out
		}
		if d <= last {
			return "" // it is late, or came out unseen: naming the one after would mislead
		}
		return d
	}
	return ""
}

// estimate says where an unconfirmed date comes from.
func estimate(n *EarningsNext) string {
	switch {
	case n == nil || !n.Estimated:
		return ""
	case n.Planned:
		return fmt.Sprintf(" Alpha Vantage expects the next around %s. That may not be confirmed by the company.", longDay(n.Date))
	case n.ListedOn != "":
		return fmt.Sprintf(" When we last could, on %s, the next was listed for %s. It may have moved.", longDay(n.ListedOn), longDay(n.Date))
	}
	return fmt.Sprintf(" Going by last year's date, the next is around %s.", longDay(n.Date))
}

func longDay(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.Format("2 January 2006")
}

func mean(x []float64) float64 {
	s := 0.0
	for _, v := range x {
		s += v
	}
	return s / float64(len(x))
}

// applyEarnings adjusts one horizon for a report that falls inside it: it caps
// short-horizon signals at plain BUY/SELL and says how far the range was
// widened (see package vol). Technical edges are measured mostly on ordinary
// days and don't survive a report intact.
//
// Where we couldn't check for a report it says so. An estimated date inside the
// horizon counts as a report; one outside, or none, can't rule a report out.
func applyEarnings(hf *HorizonForecast, info EarningsInfo, widened float64) {
	known := info.Next != nil && !info.Next.Estimated
	if info.company && !known && hf.Bars < 252 && hf.TargetDate > info.CheckedTo {
		hf.EarningsUnchecked = true
		if hf.Size != nil {
			hf.Size.Unchecked = true
		}
		switch {
		case !info.Covered:
			hf.EarningsNote = "We have no earnings dates for this company, so a report could be due before then."
		case info.CheckedTo != "":
			hf.EarningsNote = fmt.Sprintf("We could only check for earnings reports up to %s.", longDay(info.CheckedTo)) + estimate(info.Next)
		default:
			hf.EarningsNote = "We couldn't check whether an earnings report is due before then." + estimate(info.Next)
		}
		if hf.Range != nil && hf.Range.Shown && info.Covered {
			hf.Range.Note += " In those tests the earnings dates were known. This time we couldn't check them."
		}
	}
	if info.Next == nil || info.Next.BarsAway > hf.Bars || info.Next.BarsAway < 1 || hf.Bars >= 252 && !known {
		if hf.Bars >= 252 && info.Covered {
			hf.EarningsNote = "A year holds about four earnings reports."
		}
		return
	}
	hf.EarningsInside = true
	if !hf.EarningsUnchecked {
		hf.EarningsNote = fmt.Sprintf("An earnings report is due before then, on %s (%s).", info.Next.Date, timingLabel(info.Next.Time))
	}
	if widened > 1 {
		hf.EarningsNote += fmt.Sprintf(" Past reports moved the price ±%.1f%% on average, against ±%.1f%% on a normal day, so the range is %.0f%% wider.",
			100*info.AvgAbsMove, 100*info.NormalMove, 100*(widened-1))
	}
	if hf.Bars <= 5 && strings.HasPrefix(hf.Signal, "STRONG ") {
		hf.Signal = strings.TrimPrefix(hf.Signal, "STRONG ")
		hf.StatusNote += " No longer counted as a strong lean, because of the earnings report."
	}
}

func timingLabel(t string) string {
	switch t {
	case "pre":
		return "before the open"
	case "after":
		return "after the close"
	}
	return "time not announced"
}
