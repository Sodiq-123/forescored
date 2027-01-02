package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/store"
)

func TestFingerprintFiles(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dbURL := store.TestDatabaseURL(t)
	st, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }
	save := func(symbol string, asOf, target int) {
		t.Helper()
		if err := st.SaveReport(ctx, &engine.Report{OnClose: true, Symbol: symbol, AsOf: day(asOf), GeneratedAt: time.Now(),
			Horizons: []engine.HorizonForecast{{Key: "1w", Bars: 5, TargetDate: day(target), Available: true, PUp: 0.6}}}); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	getenv := func(k string) string { return map[string]string{"DATABASE_URL": dbURL, "EARNINGS_FROM": "off"}[k] }
	seal := func() (string, error) {
		out := &output{}
		err := run(ctx, []string{"server", "-fingerprints", dir}, getenv, out, out)
		return out.String(), err
	}
	file := func() string {
		b, err := os.ReadFile(filepath.Join(dir, day(-1)+".csv"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	must := func(want string) {
		t.Helper()
		if out, err := seal(); err != nil || !strings.Contains(out, want) {
			t.Fatalf("%v: %s", err, out)
		}
	}

	save("MSFT", -1, 6)
	save("AAPL", -30, -23) // its last day is over, so sealing it would prove nothing
	must("1 new fingerprints")
	first := file()
	if files, _ := filepath.Glob(filepath.Join(dir, "*")); len(files) != 1 || strings.Count(first, "\n") != 2 {
		t.Fatalf("%v: %s", files, first)
	}
	must("0 new fingerprints")
	save("BTC-USD", -1, 6) // comes in later
	must("1 new fingerprints")
	second := file()
	if line := strings.Split(first, "\n")[1]; !strings.Contains(second, line) || strings.Count(second, "\n") != 3 {
		t.Errorf("the first line must stay:\n%s", second)
	}

	// A forecast changed or removed after publishing is found out, and nothing is written over it.
	save("ETH-USD", -1, 6)
	for _, change := range []string{`UPDATE predictions SET p_up = 0.7 WHERE symbol = 'MSFT'`, `DELETE FROM predictions WHERE symbol = 'MSFT'`} {
		if _, err := st.DB().Exec(change); err != nil {
			t.Fatal(err)
		}
		if out, err := seal(); err == nil || !strings.Contains(err.Error(), "MSFT") || file() != second {
			t.Errorf("%s: %v %s", change, err, out)
		}
	}
}
