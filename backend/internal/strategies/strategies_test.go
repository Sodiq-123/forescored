package strategies

import (
	"testing"

	"github.com/sodiq/financial-market/backend/internal/pooled"
)

func TestScreenOnlyHasStocksThatStillTrade(t *testing.T) {
	m := pooled.Membership{
		"LIVE": {{"2010-01-01", ""}},
		"GONE": {{"2010-01-01", "2020-06-30"}}, // acquired while in the index
		"HALT": {{"2010-01-01", ""}},           // still listed as a member, no recent price
	}
	for _, c := range []struct {
		sym, last string
		want      bool
	}{{"LIVE", "2026-10-05", true}, {"GONE", "2020-06-30", false}, {"HALT", "2026-08-01", false}} {
		if got := inIndexNow(m, c.sym, c.last, "2026-10-06"); got != c.want {
			t.Errorf("%s last traded %s: on today's screen = %v", c.sym, c.last, got)
		}
	}
}
