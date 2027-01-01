package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/plain"
)

func TestReportViewKeepsBothParts(t *testing.T) {
	b, err := json.Marshal(reportView{Report: &engine.Report{OnClose: true, Symbol: "NVDA", Name: "NVIDIA Corporation"}, Plain: []plain.Answer{{Key: "1m", Say: "Too close to call."}}})
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"symbol":"NVDA"`) || !strings.Contains(s, `"plain":[{"key":"1m"`) {
		t.Errorf("json = %.300s", s)
	}
}

func TestPastTradeNeedsItsPrice(t *testing.T) {
	price := 10.0
	old, today := "2026-01-05", time.Now().Format(time.DateOnly)
	for _, c := range []struct {
		day   string
		entry *float64
		wants bool
	}{{old, nil, true}, {old, &price, false}, {today, nil, false}, {"", nil, false}} {
		if got := (openRequest{Symbol: "X", Amount: 1, OpenedAt: c.day, Entry: c.entry}).Valid(t.Context())["entry"] != ""; got != c.wants {
			t.Errorf("%q with price %v: refused %v", c.day, c.entry, got)
		}
	}
}
