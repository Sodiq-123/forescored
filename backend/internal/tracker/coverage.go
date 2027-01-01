package tracker

import (
	"strings"

	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// Coverage says whether every public asset really gets its daily forecast.
type Coverage struct {
	Assets  int           `json:"assets"`  // on the public list
	Current int           `json:"current"` // of those, with a forecast from their latest close
	Since   string        `json:"since"`   // the first day counted; "" before any
	Days    []CoverageDay `json:"days"`    // every trading day since, oldest first
}

// CoverageDay is how many of the assets that traded on a day were forecast from
// its close, before the next day had got under way. Later ones aren't made.
type CoverageDay struct {
	Day      string `json:"day"`
	Made     int    `json:"made"`
	Expected int    `json:"expected"`
}

func coverage(days []store.ForecastDay) Coverage { // oldest first
	c := Coverage{Assets: len(publicAssets), Days: []CoverageDay{}}
	latest := map[string]string{} // the latest day any asset of a kind has, as holidays differ between them
	made := map[string]string{}   // each asset's latest forecast
	for _, d := range days {
		if !IsPublic(d.Symbol) {
			continue
		}
		if n := len(c.Days); n == 0 || c.Days[n-1].Day != d.Day {
			c.Days = append(c.Days, CoverageDay{Day: d.Day})
		}
		today := &c.Days[len(c.Days)-1]
		today.Expected++
		latest[kind(d.Symbol)] = d.Day
		if d.Made {
			today.Made++
			made[d.Symbol] = d.Day
		}
	}
	if len(c.Days) > 0 {
		c.Since = c.Days[0].Day
	}
	for sym, day := range made {
		if day == latest[kind(sym)] {
			c.Current++
		}
	}
	return c
}

// kind groups the assets that trade on the same days.
func kind(symbol string) string {
	switch {
	case market.IsCrypto(symbol):
		return "crypto"
	case strings.HasSuffix(symbol, "=F"):
		return "commodities"
	}
	return "stocks"
}
