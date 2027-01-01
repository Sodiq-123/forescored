package market

import (
	"strings"
	"time"
)

// Venue is where something trades: which days it is open and when a day's price
// is settled. It is worked out from the symbol, so that a report saved before
// this existed can be read the same way as a new one.
type Venue struct {
	loc    *time.Location
	closes time.Duration // after midnight there
	days   calendar
}

type calendar int

const (
	weekdays calendar = iota // the holidays aren't known
	usDays                   // the holidays follow from the rules below
	everyDay
)

// zones are the exchanges whose holidays aren't known, by Yahoo suffix, and
// indices by their own symbol.
var zones = map[string]string{
	"L": "Europe/London", "IL": "Europe/London", "IR": "Europe/Dublin", "DE": "Europe/Berlin", "F": "Europe/Berlin",
	"PA": "Europe/Paris", "AS": "Europe/Amsterdam", "BR": "Europe/Brussels", "LS": "Europe/Lisbon", "MI": "Europe/Rome",
	"MC": "Europe/Madrid", "SW": "Europe/Zurich", "VI": "Europe/Vienna", "ST": "Europe/Stockholm", "CO": "Europe/Copenhagen",
	"OL": "Europe/Oslo", "HE": "Europe/Helsinki", "WA": "Europe/Warsaw", "AT": "Europe/Athens", "IS": "Europe/Istanbul",
	"T": "Asia/Tokyo", "HK": "Asia/Hong_Kong", "SS": "Asia/Shanghai", "SZ": "Asia/Shanghai", "KS": "Asia/Seoul", "KQ": "Asia/Seoul",
	"TW": "Asia/Taipei", "TWO": "Asia/Taipei", "NS": "Asia/Kolkata", "BO": "Asia/Kolkata", "SI": "Asia/Singapore",
	"KL": "Asia/Kuala_Lumpur", "JK": "Asia/Jakarta", "BK": "Asia/Bangkok", "TA": "Asia/Jerusalem", "SR": "Asia/Riyadh",
	"AX": "Australia/Sydney", "NZ": "Pacific/Auckland", "TO": "America/Toronto", "V": "America/Toronto", "NE": "America/Toronto",
	"SA": "America/Sao_Paulo", "MX": "America/Mexico_City", "JO": "Africa/Johannesburg", "NYB": "America/New_York",
	"^FTSE": "Europe/London", "^GDAXI": "Europe/Berlin", "^FCHI": "Europe/Paris", "^AEX": "Europe/Amsterdam", "^BFX": "Europe/Brussels",
	"^IBEX": "Europe/Madrid", "^SSMI": "Europe/Zurich", "^OMX": "Europe/Stockholm", "^STOXX50E": "Europe/Berlin", "^STOXX": "Europe/Berlin",
	"^N225": "Asia/Tokyo", "^HSI": "Asia/Hong_Kong", "^KS11": "Asia/Seoul", "^TWII": "Asia/Taipei", "^NSEI": "Asia/Kolkata",
	"^BSESN": "Asia/Kolkata", "^STI": "Asia/Singapore", "^KLSE": "Asia/Kuala_Lumpur", "^JKSE": "Asia/Jakarta", "^AXJO": "Australia/Sydney",
	"^NZ50": "Pacific/Auckland", "^GSPTSE": "America/Toronto", "^BVSP": "America/Sao_Paulo", "^MXX": "America/Mexico_City",
}

var usIndices = map[string]bool{
	"^GSPC": true, "^IXIC": true, "^DJI": true, "^RUT": true, "^NDX": true, "^NYA": true, "^OEX": true, "^SOX": true, "^VIX": true, "^VIX3M": true,
	"^SKEW": true, "^VVIX": true, "^TNX": true, "^TYX": true, "^FVX": true, "^IRX": true,
}

// VenueOf finds an instrument's venue. US futures count as US: checked against
// their stored prices since 2004, they have a bar on the same days as the stock
// exchanges but for one or two holidays.
func VenueOf(symbol string, class AssetClass) Venue {
	s := strings.ToUpper(symbol)
	if class == ClassCrypto || class == "" && IsCrypto(s) {
		return Venue{time.UTC, 24 * time.Hour, everyDay}
	}
	if strings.HasSuffix(s, "=X") { // currencies: around the clock on weekdays
		return Venue{time.UTC, 24 * time.Hour, weekdays}
	}
	key := s
	if i := strings.LastIndex(s, "."); i > 0 {
		key = s[i+1:]
	}
	index := strings.HasPrefix(s, "^")
	switch zone, foreign := zones[key]; {
	case foreign && (index || key != s): // "V" and "T" alone are US shares
		return Venue{location(zone), 18 * time.Hour, weekdays} // by six every one of them has shut
	case index && !usIndices[s], key != s:
		return Venue{time.UTC, 24 * time.Hour, weekdays}
	case strings.HasSuffix(s, "=F"):
		return Venue{location("America/New_York"), 17 * time.Hour, usDays}
	}
	return US
}

// US is the American stock exchanges.
var US = Venue{location("America/New_York"), 16 * time.Hour, usDays}

func location(name string) *time.Location {
	if loc, err := time.LoadLocation(name); err == nil {
		return loc
	}
	return time.UTC
}

// Sure reports whether the trading days ahead are known. Where they aren't,
// a day named may turn out to be a holiday.
func (v Venue) Sure() bool { return v.days != weekdays }

// Open reports whether a day (YYYY-MM-DD) is a trading day, as far as is known.
func (v Venue) Open(day string) bool {
	d, err := time.Parse(time.DateOnly, day)
	return err == nil && v.open(d)
}

func (v Venue) open(d time.Time) bool {
	switch {
	case v.days == everyDay:
		return true
	case d.Weekday() == time.Saturday || d.Weekday() == time.Sunday:
		return false
	}
	return v.days != usDays || !usHoliday(d)
}

// After is the nth trading day after a day that had a price. Where holidays
// aren't known, a day that was over when the prices were fetched (at seen, or
// zero) and brought none was a holiday, so it isn't counted.
func (v Venue) After(day string, n int, seen time.Time) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return ""
	}
	for n > 0 {
		d = d.AddDate(0, 0, 1)
		if v.open(d) && (v.Sure() || seen.IsZero() || seen.Before(v.ClosesAt(d.Format(time.DateOnly)))) {
			n--
		}
	}
	return d.Format(time.DateOnly)
}

// Between counts the trading days after one day, up to and including another.
func (v Venue) Between(from, to string) int {
	a, err1 := time.Parse(time.DateOnly, from)
	b, err2 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil {
		return 0
	}
	n := 0
	for d := a.AddDate(0, 0, 1); !d.After(b); d = d.AddDate(0, 0, 1) {
		if v.open(d) {
			n++
		}
	}
	return n
}

// ClosesAt is when a day's price is settled, or the zero time for a bad date.
func (v Venue) ClosesAt(day string) time.Time {
	d, err := time.ParseInLocation(time.DateOnly, day, v.loc)
	if err != nil {
		return time.Time{}
	}
	// Not d.Add: on the day the clocks change that would be an hour out.
	return time.Date(d.Year(), d.Month(), d.Day(), int(v.closes/time.Hour), 0, 0, 0, v.loc)
}

// Today is the date at the venue.
func (v Venue) Today(now time.Time) string { return now.In(v.loc).Format(time.DateOnly) }

// LastOpen is the latest trading day that had begun by a moment.
func (v Venue) LastOpen(at time.Time) string {
	d, _ := time.Parse(time.DateOnly, v.Today(at))
	for !v.open(d) {
		d = d.AddDate(0, 0, -1)
	}
	return d.Format(time.DateOnly)
}

// usHoliday reports whether the American exchanges are shut all day by their
// standing rules. They also shut for a storm or a president's funeral, about once
// in three years, which nobody can know ahead.
func usHoliday(d time.Time) bool {
	y, m, day := d.Date()
	wd := d.Weekday()
	// A holiday on a Sunday is kept on the Monday, one on a Saturday on the Friday.
	fixed := func(month time.Month, date int) bool {
		switch wd {
		case time.Monday:
			return m == month && (day == date || day == date+1)
		case time.Friday:
			return m == month && (day == date || day == date-1)
		}
		return m == month && day == date
	}
	nth := func(month time.Month, weekday time.Weekday, n int) bool {
		return m == month && wd == weekday && (day-1)/7 == n-1
	}
	switch {
	case m == time.January && (day == 1 || day == 2 && wd == time.Monday): // on a Saturday it isn't kept: the Friday closes the year's books
	case y >= 1998 && nth(time.January, time.Monday, 3): // Martin Luther King Day
	case nth(time.February, time.Monday, 3): // Presidents' Day
	case d.Format(time.DateOnly) == easter(y).AddDate(0, 0, -2).Format(time.DateOnly): // Good Friday
	case m == time.May && wd == time.Monday && day > 24: // Memorial Day
	case y >= 2022 && fixed(time.June, 19):
	case fixed(time.July, 4):
	case nth(time.September, time.Monday, 1): // Labor Day
	case nth(time.November, time.Thursday, 4): // Thanksgiving
	case fixed(time.December, 25):
	default:
		return false
	}
	return true
}

// easter is Easter Sunday in the Gregorian calendar (the Meeus/Jones/Butcher sum).
func easter(y int) time.Time {
	a, b, c := y%19, y/100, y%100
	h := (19*a + b - b/4 - (b-(b+8)/25+1)/3 + 15) % 30
	l := (32 + 2*(b%4) + 2*(c/4) - h - c%4) % 7
	m := (a + 11*h + 22*l) / 451
	n := h + l - 7*m + 114
	return time.Date(y, time.Month(n/31), n%31+1, 0, 0, 0, 0, time.UTC)
}
