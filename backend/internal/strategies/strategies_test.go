package strategies

import (
	"context"
	"encoding/json"
	"fmt"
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

type kv struct{ body string }

func (k kv) Setting(_ context.Context, _ string, v any) (bool, error) {
	return true, json.Unmarshal([]byte(k.body), v)
}
func (k kv) SetSetting(context.Context, string, any) error { return nil }

func TestResultsByOtherRulesAreNotShown(t *testing.T) {
	for body, want := range map[string]bool{`{}`: rules == 1, fmt.Sprintf(`{"rules":%d}`, rules): true, fmt.Sprintf(`{"rules":%d}`, rules+1): false} {
		if got := (&Service{Store: kv{body}}).Results(t.Context()) != nil; got != want {
			t.Errorf("%s: shown %v, want %v", body, got, want)
		}
	}
}
