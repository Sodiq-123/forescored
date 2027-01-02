package api

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

// What is sealed before the result must be what anyone can work out from the
// public file after it, with every kind of forecast in it.
func TestFingerprintsCheckOutAgainstTheCSV(t *testing.T) {
	st := store.OpenTest(t)
	ctx := context.Background()
	now := time.Date(2024, 1, 2, 23, 0, 0, 0, time.UTC)
	for _, sym := range []string{"AAPL", "GC=F", "IREN"} { // IREN isn't public
		if err := st.SaveReport(ctx, &engine.Report{OnClose: true, Symbol: sym, AsOf: "2024-01-02", GeneratedAt: now, Price: 10, Horizons: []engine.HorizonForecast{
			{Key: "1d", Bars: 1, TargetDate: "2024-01-03", Available: true, PUp: 1.0 / 3, Signal: "NO EDGE", Status: "no_edge"},
			{Key: "1w", Bars: 5, TargetDate: "2024-01-09", Available: true, PUp: 0.1 + 0.2, Signal: "STRONG BUY", Status: "validated"}}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.DB().Exec(`UPDATE predictions SET method = 3, p10 = -0.0123456789012345, p90 = 1e-7, base_rate = 0.53, size_tested = true, usual_move = 0.01,
		p_big = 0.31415926535, big_move = 0.0271828, big_base = 0.2 WHERE horizon = '1d'`); err != nil {
		t.Fatal(err)
	}
	trk := &tracker.Tracker{Store: st}
	sealed, err := trk.Fingerprints(ctx, now)
	if err != nil || len(sealed) != 4 {
		t.Fatalf("%+v %v", sealed, err)
	}
	want := map[string]string{}
	day := "symbol,horizon,asOf,sha256\n"
	for _, s := range sealed {
		if !s.Open {
			t.Errorf("%+v is still open", s)
		}
		want[s.Symbol+s.Horizon] = s.Hash
		day += s.Symbol + "," + s.Horizon + "," + s.AsOf + "," + s.Hash + "\n"
	}
	due, err := st.DuePredictions(ctx, "2024-12-31")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range due {
		if err := st.ResolvePrediction(ctx, p.ID, p.TargetDate, -0.05); err != nil {
			t.Fatal(err)
		}
	}

	ts := httptest.NewServer(newTestServer(t, st))
	defer ts.Close()
	res, err := newClient(t, ts.URL).c.Get(ts.URL + "/api/public/track-record.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	file, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(file))).ReadAll()
	if err != nil || len(rows) != 5 {
		t.Fatalf("%v %v", rows, err)
	}
	col := map[string]int{}
	for i, name := range rows[0] {
		col[name] = i
	}
	for _, r := range rows[1:] {
		var said []string
		for _, name := range tracker.ClaimColumns {
			i, ok := col[name]
			if !ok {
				t.Fatalf("the CSV has no %s", name)
			}
			said = append(said, r[i])
		}
		sum := sha256.Sum256([]byte(strings.Join(said, ",")))
		if key := r[col["symbol"]] + r[col["horizon"]]; hex.EncodeToString(sum[:]) != want[key] {
			t.Errorf("%s doesn't check out: %v", key, said)
		}
	}

	// The checker we give people agrees, and notices a changed forecast.
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 to run record/verify.py with")
	}
	dir := t.TempDir()
	script, err := os.ReadFile("../../../record/verify.py")
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	check, honest := write("verify.py", string(script)), write("honest.csv", string(file))
	write("2024-01-02.csv", day)
	if out, err := exec.Command(python, "-I", check, honest).CombinedOutput(); err != nil || !strings.Contains(string(out), "4 scored forecasts match") {
		t.Errorf("%v: %s", err, out)
	}
	edited := write("edited.csv", strings.Replace(string(file), "0.31415926535", "0.11415926535", 1))
	if out, err := exec.Command(python, "-I", check, edited).CombinedOutput(); err == nil || !strings.Contains(string(out), "1 don't match") {
		t.Errorf("an edited forecast passed: %s", out)
	}
}
