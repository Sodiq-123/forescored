package engine

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sodiq/financial-market/backend/internal/say"
)

// What a report says when something was missing. The details go to the log.
const (
	aiFailed         = "The AI couldn't read the news this time, so a word list marked the headlines instead."
	fearGreedMissing = "The crypto fear and greed index couldn't be fetched, so it was left out."
	fundingMissing   = "We couldn't get what traders pay to hold bets on this coin, so that was left out."
	nasdaqPrices     = "Our usual source of prices isn't answering. These go back 10 years and leave out dividends, so forecasts a year ahead are weaker."
	coingeckoPrices  = "These prices go back only about a year, so there are no forecasts further ahead."
	leftOut          = "Some of the numbers our model reads don't go back far enough here, so they were left out."
	somethingMissing = "Some of the data couldn't be fetched, so it was left out."
)

func tooFew(symbol string, days int, asOf string) error {
	by := "so far"
	if asOf != "" {
		by = "by then"
	}
	return say.Errorf("%s has only %d days of prices %s. We need at least 300 to test a forecast.", symbol, days, by)
}

// Reports saved before these sentences said the same with keys, addresses,
// request numbers and billing errors in them.
var oldNotes = []struct{ starts, now string }{
	{"Inputs skipped for insufficient history", leftOut},
	{"Left out, because they don't go back", leftOut},
	{"Only ", "There isn't much price history here, so the test results are rough."},
	{"ANTHROPIC_API_KEY", ""}, // the news doesn't move the forecast, and the news section says who marked it
	{"Crypto Fear & Greed", fearGreedMissing},
	{"Perpetual-futures funding", fundingMissing},
	{"Using the Nasdaq fallback", nasdaqPrices},
	{"Using the CoinGecko fallback", coingeckoPrices},
	{"Price history was fetched", "We couldn't get newer prices, so these are the last ones we had."},
	{"Could not load", "Some of the market prices we compare it with couldn't be fetched, so they were left out."},
}

// technical is anything only the person running the server has a use for.
var technical = regexp.MustCompile(`https?://|[A-Z]{3,}_[A-Z_]{3,}|[Rr]equest-ID|[Ww]orkspace-ID|\breq_|\bwrkspc_|billing|credit balance|\bstream error\b|\b(api|http|status) ?[45]\d\d\b|[{}]`)

// CleanNotes rewords what a saved report says about its own making, so that one
// made before a rule on wording is read under it.
func (r *Report) CleanNotes() {
	if r.News.Error != "" {
		r.News.Error = aiFailed
	}
	notes := make([]string, 0, len(r.Warnings))
	for _, w := range r.Warnings {
		for _, o := range oldNotes {
			if strings.HasPrefix(w, o.starts) {
				w = o.now
				break
			}
		}
		if technical.MatchString(w) {
			w = somethingMissing
		}
		if w != "" && !slices.Contains(notes, w) {
			notes = append(notes, w)
		}
	}
	r.Warnings = notes
	for i := range r.Horizons {
		if h := &r.Horizons[i]; technical.MatchString(h.Reason) {
			h.Reason = "Something went wrong with this one, so there's no forecast this time."
		}
	}
	if i := strings.Index(r.Narrative, "Set ANTHROPIC_API_KEY"); i >= 0 {
		r.Narrative = strings.TrimSpace(r.Narrative[:i])
	}
}
