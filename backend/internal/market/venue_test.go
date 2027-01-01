package market

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// Every day the New York Stock Exchange was shut on a weekday, read off the
// stored prices of AAPL, SPY and ^GSPC, which agree.
func TestUSHolidays(t *testing.T) {
	shut := map[int]string{
		2010: "01-01 01-18 02-15 04-02 05-31 07-05 09-06 11-25 12-24",
		2011: "01-17 02-21 04-22 05-30 07-04 09-05 11-24 12-26", // New Year's Day on a Saturday isn't kept
		2021: "01-01 01-18 02-15 04-02 05-31 07-05 09-06 11-25 12-24",
		2022: "01-17 02-21 04-15 05-30 06-20 07-04 09-05 11-24 12-26", // the first year Juneteenth was kept
		2023: "01-02 01-16 02-20 04-07 05-29 06-19 07-04 09-04 11-23 12-25",
		2026: "01-01 01-19 02-16 04-03 05-25 06-19 07-03 09-07 11-26 12-25",
		2027: "01-01 01-18 02-15 03-26 05-31 06-18 07-05 09-06 11-25 12-24",
	}
	for y, want := range shut {
		var got []string
		for d := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() == y; d = d.AddDate(0, 0, 1) {
			if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday && !US.open(d) {
				got = append(got, d.Format("01-02"))
			}
		}
		if !slices.Equal(got, strings.Fields(want)) {
			t.Errorf("%d: shut on %v, want %s", y, got, want)
		}
	}
}

func TestVenueDays(t *testing.T) {
	for _, c := range []struct {
		symbol string
		class  AssetClass
		from   string
		n      int
		want   string
		sure   bool
	}{
		{"AAPL", ClassEquity, "2026-12-31", 1, "2027-01-04", true}, // New Year's Day is a Friday
		{"SPY", ClassETF, "2026-12-31", 5, "2027-01-08", true},
		{"^GSPC", ClassIndex, "2027-03-25", 1, "2027-03-29", true}, // Good Friday
		{"GC=F", ClassFuture, "2026-12-24", 1, "2026-12-28", true},
		{"BTC-USD", ClassCrypto, "2026-12-31", 1, "2027-01-01", true},
		{"SAP.DE", ClassEquity, "2026-12-30", 1, "2026-12-31", false},
		{"T", ClassEquity, "2026-12-31", 1, "2027-01-04", true}, // a US share, not Tokyo
		{"7203.T", ClassEquity, "2026-12-30", 1, "2026-12-31", false},
	} {
		v := VenueOf(c.symbol, c.class)
		if got := v.After(c.from, c.n, time.Time{}); got != c.want || v.Sure() != c.sure {
			t.Errorf("%s: %d after %s = %s (sure %v), want %s (%v)", c.symbol, c.n, c.from, got, v.Sure(), c.want, c.sure)
		}
	}
	if n := US.Between("2026-12-31", "2027-01-04"); n != 1 {
		t.Errorf("trading days from New Year's Eve to 4 January = %d, want 1", n)
	}
}

func TestVenueLearnsAHolidayFromTheMissingPrice(t *testing.T) {
	xetra := VenueOf("SAP.DE", ClassEquity) // shut on 31 December, which we don't know
	morning, night := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 22, 0, 0, 0, time.UTC)
	if got := xetra.After("2026-12-30", 1, morning); got != "2026-12-31" {
		t.Errorf("that morning: %s", got)
	}
	if got := xetra.After("2026-12-30", 1, night); got != "2027-01-01" {
		t.Errorf("once the day is over without a price: %s", got)
	}
	// A known trading day without a price means the provider is late.
	if got := US.After("2026-12-29", 1, night); got != "2026-12-30" {
		t.Errorf("AAPL: %s", got)
	}
}

func TestVenueCloses(t *testing.T) {
	for symbol, want := range map[string]string{
		"AAPL": "2026-12-31T21:00:00Z", "GC=F": "2026-12-31T22:00:00Z", "BTC-USD": "2027-01-01T00:00:00Z", "SAP.DE": "2026-12-31T17:00:00Z",
	} {
		class := ClassEquity
		if IsCrypto(symbol) {
			class = ClassCrypto
		}
		if got := VenueOf(symbol, class).ClosesAt("2026-12-31").UTC().Format(time.RFC3339); got != want {
			t.Errorf("%s closes at %s, want %s", symbol, got, want)
		}
	}
	if got := US.ClosesAt("2027-03-14").UTC().Hour(); got != 20 { // the clocks went forward that morning
		t.Errorf("closes at %d:00 UTC in summer time, want 20:00", got)
	}
}
