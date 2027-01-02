package tracker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/sodiq/financial-market/backend/internal/store"
)

// A fingerprint is the SHA-256 of everything a public forecast says. Published
// before the result is known, it shows later that the forecast wasn't changed:
// any change gives a different one, and it doesn't give the forecast away.

// ClaimColumns are the columns of the public CSV that make up a forecast's
// claim, in order. record/verify.py has the same list. They hold what was said,
// never how it turned out. Changing them would break every fingerprint already
// published.
var ClaimColumns = []string{"symbol", "horizon", "asOf", "madeOn", "method", "signal", "status", "pUp", "usualRate", "sizeChance", "sizeLimit", "sizeBase", "low", "high"}

// Num writes a number as the public CSV does: every digit, and "" for none.
func Num(f *float64) string {
	if f == nil {
		return ""
	}
	return strconv.FormatFloat(*f, 'f', -1, 64)
}

func (f PublicForecast) claim() string {
	return strings.Join([]string{f.Symbol, f.Horizon, f.AsOf, f.MadeOn, strconv.Itoa(f.Method), f.Signal, f.Status, Num(&f.PUp), Num(f.UsualRate),
		Num(f.SizeChance), Num(f.SizeLimit), Num(f.SizeBase), Num(f.Low), Num(f.High)}, ",")
}

// Fingerprint is the SHA-256 of the forecast's claim, in hex.
func (f PublicForecast) Fingerprint() string {
	sum := sha256.Sum256([]byte(f.claim()))
	return hex.EncodeToString(sum[:])
}

// Sealed is a public forecast's fingerprint.
type Sealed struct {
	Symbol, Horizon, AsOf, Hash string
	Open                        bool // its last day isn't over: a fingerprint published now proves something
}

// Fingerprints returns those of every forecast that counts in the public
// record and was made from a final close.
func (t *Tracker) Fingerprints(ctx context.Context, now time.Time) ([]Sealed, error) {
	open, err := t.Store.OpenPredictions(ctx, math.MaxInt32)
	if err != nil {
		return nil, err
	}
	scored, err := t.Store.ResolvedPredictions(ctx)
	if err != nil {
		return nil, err
	}
	today := now.UTC().Format(time.DateOnly)
	var out []Sealed
	for _, p := range append(open, scored...) {
		if !IsPublic(p.Symbol) || p.OnClose == nil || !*p.OnClose {
			continue
		}
		f := forecastOf(p)
		out = append(out, Sealed{Symbol: f.Symbol, Horizon: f.Horizon, AsOf: f.AsOf, Hash: f.Fingerprint(), Open: !p.Resolved && p.TargetDate >= today})
	}
	return out, nil
}

// forecastOf is the public form of what a forecast said, without its outcome.
func forecastOf(p store.Prediction) PublicForecast {
	f := PublicForecast{Symbol: p.Symbol, Horizon: p.Horizon, MadeOn: p.CreatedAt[:len(time.DateOnly)], Signal: p.Signal, Status: p.Status, PUp: p.PUp,
		Method: p.Method, Class: p.Class, AsOf: p.AsOf, UsualRate: p.BaseRate, Low: p.P10, High: p.P90, OnClose: p.OnClose}
	if c, ok := sizeForecast(p); ok {
		// Processors differ in the last digits of Expm1, and a fingerprint can't.
		limit := math.Round(math.Expm1(c.limit)*1e9) / 1e9
		f.SizeChance, f.SizeLimit, f.SizeWarned, f.SizeBase = &c.chance, &limit, &c.warned, &c.base
	}
	return f
}
