package pooled

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseSP500(t *testing.T) {
	filler := func(row string) string {
		var b strings.Builder
		for i := range 120 {
			fmt.Fprintf(&b, row, i)
		}
		return b.String()
	}
	const old, now = "ticker,start_date,end_date\n", "ticker,company,start_date,end_date\n"

	m, err := parseSP500(now + "BRK.B,Berkshire Hathaway,2010-02-16,\nAAL,\"Alexander, Alexander\",1996-01-02,1997-01-15\nAAL,American Airlines,2015-03-23,2024-09-23\n" + filler("T%d,Some Company,2001-01-02,\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !m.MemberOn("BRK-B", "2020-01-02") || len(m["AAL"]) != 2 || m.MemberOn("AAL", "2005-01-03") || !m.MemberOn("AAL", "2016-01-04") {
		t.Errorf("wrong membership: %v %v", m["BRK-B"], m["AAL"])
	}
	if m, err := parseSP500(old + filler("T%d,2001-01-02,2002-01-02\n")); err != nil || !m.MemberOn("T5", "2001-06-01") {
		t.Errorf("a file without company names should still work: %v", err)
	}
	if _, err := parseSP500("symbol,joined,left\n" + filler("T%d,2001-01-02,\n")); err == nil {
		t.Error("unknown columns were accepted")
	}
	if _, err := parseSP500(now + filler("T%d,2001-01-02,Some Company,\n")); err == nil {
		t.Error("a company name was accepted as a date")
	}
}

func TestReusedTickerIsNotTheMember(t *testing.T) {
	member := func(d string) bool { return d <= "2025-08-08" }
	dates := []string{"2025-03-14", "2025-03-17", "2025-09-12", "2025-09-15"}
	for _, c := range []struct {
		name string
		p    []float64
		want bool
	}{
		{"another company's prices", []float64{700e6, 218, 200, 190}, true},
		{"adjusted to millions", []float64{1373172, 637544, 24285, 2}, true},
		{"a thousandfold day", []float64{0.5, 450, 24, 2}, true},
		{"a real crash", []float64{100, 32, 30, 29}, false},
		{"reused after it left the index", []float64{12, 12, 11, 0.4}, false},
	} {
		if got := WrongCompany(dates, c.p, member); got != c.want {
			t.Errorf("%s: WrongCompany = %v", c.name, got)
		}
	}
}
