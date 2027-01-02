package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sodiq/financial-market/backend/internal/tracker"
)

var fingerprintHeader = []string{"symbol", "horizon", "asOf", "sha256"}

// writeFingerprints adds the fingerprints of the public forecasts still open to
// dir, one file for each day the forecasts were made from (see record/README.md).
// Lines already there never change. If one no longer matches its forecast, it
// says so and writes nothing.
func writeFingerprints(ctx context.Context, stdout io.Writer, trk *tracker.Tracker, dir string, now time.Time) error {
	all, err := trk.Fingerprints(ctx, now)
	if err != nil {
		return err
	}
	byDay := map[string][]tracker.Sealed{}
	for _, s := range all {
		byDay[s.AsOf] = append(byDay[s.AsOf], s)
	}
	files := map[string][]byte{}
	added, late := 0, 0
	var changed []error
	days := slices.Sorted(maps.Keys(byDay))
	for _, day := range days {
		path := filepath.Join(dir, day+".csv")
		have, err := readFingerprints(path)
		if err != nil {
			return err
		}
		n := 0
		for _, s := range byDay[day] {
			key := s.Symbol + "," + s.Horizon
			switch old, ok := have[key]; {
			case ok && old != s.Hash:
				changed = append(changed, fmt.Errorf("%s: %s %s no longer matches its published fingerprint", path, s.Symbol, s.Horizon))
			case ok:
			case s.Open:
				have[key], n = s.Hash, n+1
			default:
				late++
			}
		}
		if n == 0 {
			continue
		}
		added += n
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		_ = w.Write(fingerprintHeader)
		for _, s := range slices.SortedFunc(slices.Values(byDay[day]), func(a, b tracker.Sealed) int {
			return bytes.Compare([]byte(a.Symbol+","+a.Horizon), []byte(b.Symbol+","+b.Horizon))
		}) {
			if h, ok := have[s.Symbol+","+s.Horizon]; ok {
				_ = w.Write([]string{s.Symbol, s.Horizon, day, h})
				delete(have, s.Symbol+","+s.Horizon)
			}
		}
		for key := range have { // published, but the forecast is gone
			changed = append(changed, fmt.Errorf("%s: %s has a published fingerprint but is no longer in the record", path, key))
		}
		if w.Flush(); w.Error() != nil {
			return w.Error()
		}
		files[path] = buf.Bytes()
	}
	if len(changed) > 0 {
		return errors.Join(append(changed, errors.New("nothing was written"))...)
	}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, files[path], 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmp, path); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "wrote", path)
	}
	fmt.Fprintf(stdout, "%d new fingerprints. Every earlier one still matches its forecast.\n", added)
	if late > 0 {
		fmt.Fprintf(stdout, "%d forecasts got none, because their last day was over: a fingerprint made then proves nothing.\n", late)
	}
	return nil
}

// readFingerprints returns a day's published fingerprints by "symbol,horizon".
func readFingerprints(path string) (map[string]string, error) {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := csv.NewReader(bytes.NewReader(b)).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(rows) == 0 || !slices.Equal(rows[0], fingerprintHeader) {
		return nil, fmt.Errorf("%s isn't a fingerprint file", path)
	}
	for _, r := range rows[1:] {
		out[r[0]+","+r[1]] = r[3]
	}
	return out, nil
}
