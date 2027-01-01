package store

import (
	"context"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
)

func TestMarkedTo(t *testing.T) {
	st, ctx := OpenTest(t), context.Background()
	for _, day := range []string{"2026-12-28", "2026-12-29", "2026-12-30"} {
		r := &engine.Report{Symbol: "AAPL", Class: "equity", AsOf: day, GeneratedAt: time.Now(),
			Horizons: []engine.HorizonForecast{{Key: "1d", Bars: 1, Available: true, TargetDate: "2026-12-31"}, {Key: "1w", Bars: 5, Available: true, TargetDate: "2027-01-06"}}}
		if err := st.SaveReport(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.db.Exec(`UPDATE predictions SET resolved = true, realized_return = 0.01 WHERE horizon = '1d' AND as_of < '2026-12-30'`); err != nil {
		t.Fatal(err)
	}
	// Closed without a price to mark it by: that is no mark.
	if _, err := st.db.Exec(`UPDATE predictions SET resolved = true WHERE horizon = '1w'`); err != nil {
		t.Fatal(err)
	}
	got, err := st.MarkedTo(ctx, []string{"AAPL", "MSFT"})
	if err != nil || len(got) != 1 || len(got["AAPL"]) != 1 || got["AAPL"]["1d"] != "2026-12-29" {
		t.Errorf("%v %v", got, err)
	}
}
