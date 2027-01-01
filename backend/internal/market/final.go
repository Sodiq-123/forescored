package market

import (
	"slices"
	"time"
)

// Location is where the instrument's trading days are counted.
func (s *Series) Location() *time.Location {
	loc, err := time.LoadLocation(s.Meta.Timezone) // "" is UTC
	if err != nil {
		return time.FixedZone("exchange", s.Meta.GMTOffset)
	}
	return loc
}

// Final reports whether bar i's close can't change any more: a later bar
// exists, or the history was fetched after that day ended at the exchange. A
// price kept from before its day ended is never one.
func (s *Series) Final(i int) bool {
	if i < 0 || i >= len(s.Bars) || slices.Contains(s.Meta.Early, s.Bars[i].Date) {
		return false
	}
	return i < len(s.Bars)-1 || s.Bars[i].Date < s.FetchedAt.In(s.Location()).Format(time.DateOnly)
}

// LastFinal is the index of the last bar whose close is final, or -1.
func (s *Series) LastFinal() int {
	i := len(s.Bars) - 1
	for i >= 0 && !s.Final(i) {
		i--
	}
	return i
}

// stillEarly are the days kept from an older copy that a newer download has no
// bar for and whose stored price isn't their close.
func stillEarly(old, fresh *Series) (days []string) {
	have := make(map[string]bool, len(fresh.Bars))
	for _, b := range fresh.Bars {
		have[b.Date] = true
	}
	for i := range old.Bars {
		if d := old.Bars[i].Date; !have[d] && !old.Final(i) {
			days = append(days, d)
		}
	}
	return days
}
