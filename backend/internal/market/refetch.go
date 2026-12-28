package market

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

// minHistory is the fewest bars that count as a history. Fewer is a stub: a
// new listing, or what a provider returns for a company that stopped trading.
const minHistory = 30

// Stub reports whether a cached series is too short to be a history.
func Stub(s *Series) bool { return len(s.Bars) < minHistory }

// Suspect says why a cached history should be downloaded again, or "": it may
// hold two providers' prices joined at different levels, or it is a stub that
// may have replaced a longer history. Funding rates share the
// cache but aren't prices, so they are never suspect.
func Suspect(s *Series) string {
	switch s.Meta.Provider {
	case "funding":
		return ""
	}
	if Stub(s) {
		return fmt.Sprintf("only %d bars: a new listing, or a delisted company's lost history", len(s.Bars))
	}
	switch s.Meta.Provider {
	case "coingecko", "nasdaq", "twelvedata":
		return "came from " + s.Meta.Provider + ", a fallback"
	}
	if i := findSeam(s.Bars); i > 0 {
		return fmt.Sprintf("jumped %+.0f%% on %s, possibly a join of two providers", 100*(s.Bars[i].Close/s.Bars[i-1].Close-1), s.Bars[i].Date)
	}
	return ""
}

// joinWindows are the only dates where the old bug can have left a join. It
// ran from the first version (4 Oct 2026) to its fix (26 Dec 2026), and joined
// at the first bar of the fallback's history: 365 days back for CoinGecko, ten
// years for Nasdaq and 5,000 bars for Twelve Data. A jump on any other date
// came with the provider's own data, and downloading it again won't change it.
var joinWindows = [][2]string{
	{"2025-09-27", "2025-12-31"}, // CoinGecko
	{"2016-09-27", "2016-12-31"}, // Nasdaq
	{"2006-10-01", "2007-03-31"}, // Twelve Data, stocks
	{"2013-01-15", "2013-04-30"}, // Twelve Data, crypto (trades every day)
}

func inJoinWindow(date string) bool {
	return slices.ContainsFunc(joinWindows, func(w [2]string) bool { return w[0] <= date && date <= w[1] })
}

// findSeam returns the index of the largest level jump that looks like two
// price levels joined together, or 0.
//
// Real crashes happen on heavy trading and wide days. At a join only the level
// changes: the price opens at the new level and stays there, while volume and
// the day's range are ordinary for the weeks that follow. A join of under 3%
// can't be told from an ordinary day, and does little harm.
func findSeam(b []Bar) int {
	const (
		side    = 20   // bars compared on each side
		minJump = 0.03 // log
	)
	worst, at := 0.0, 0
	for i := side + 1; i+side < len(b); i++ {
		if !inJoinWindow(b[i].Date) || b[i-1].Close <= 0 || b[i].Close <= 0 || b[i].Open <= 0 {
			continue
		}
		jump := math.Log(b[i].Close / b[i-1].Close)
		size := math.Abs(jump)
		if size < minJump || size <= worst {
			continue
		}
		if math.Log(b[i].Open/b[i-1].Close)/jump < 0.8 {
			continue // most of the move came during the day
		}
		before, after := b[i-side:i], b[i+1:i+1+side]
		if size < 3*max(typicalMove(before), typicalMove(after)) {
			continue
		}
		level := func(x []Bar) float64 { return median(x, func(b Bar) float64 { return b.Close }) }
		if math.Log(level(after)/level(before))/jump < 0.7 {
			continue // a bad print that went back
		}
		width := func(b Bar) float64 { return b.High - b.Low }
		if width(b[i]) > 2*median(after, width) {
			continue
		}
		volume := func(b Bar) float64 { return b.Volume }
		if b[i].Volume > 1.3*median(after, volume) {
			continue
		}
		worst, at = size, i
	}
	return at
}

// typicalMove is the median size of a daily move, as a log return.
func typicalMove(b []Bar) float64 {
	var moves []float64
	for i := 1; i < len(b); i++ {
		if b[i-1].Close > 0 && b[i].Close > 0 {
			moves = append(moves, math.Abs(math.Log(b[i].Close/b[i-1].Close)))
		}
	}
	return middle(moves)
}

func median(b []Bar, f func(Bar) float64) float64 {
	x := make([]float64, len(b))
	for i := range b {
		x[i] = f(b[i])
	}
	return middle(x)
}

func middle(x []float64) float64 {
	if len(x) == 0 {
		return 0
	}
	slices.Sort(x)
	return x[len(x)/2]
}

// Refetch downloads a history again in full and replaces old, its cached copy,
// if the new one passes checkReplacement. Nothing is joined: the result is one
// provider's series or an error, and on an error the cache is unchanged.
//
// Twelve Data is left out because its calls are metered. A rate limit is
// returned at once (ErrRateLimited): going on to a fallback would fetch the
// kind of history this is meant to replace. The error is ErrNotFound only when
// every provider answered and none has a usable history; one that didn't answer
// may still have it.
func (s *Service) Refetch(ctx context.Context, symbol string, old *Series) (*Series, error) {
	var errs []error
	unanswered := false
	for _, p := range s.providers {
		if p.Name() == "twelvedata" {
			continue
		}
		ser, err := p.Fetch(ctx, symbol)
		if errors.Is(err, ErrRateLimited) || ctx.Err() != nil {
			return nil, err
		}
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err == nil {
			err = checkReplacement(old, ser)
		} else {
			unanswered = true
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p.Name(), err))
			continue
		}
		return ser, s.cache.Put(symbol, ser)
	}
	if !unanswered {
		errs = append(errs, fmt.Errorf("no free provider has a usable history: %w", ErrNotFound))
	}
	return nil, errors.Join(errs...)
}

// checkReplacement reports why fresh must not replace old.
func checkReplacement(old, fresh *Series) error {
	if len(fresh.Bars) < minHistory {
		return fmt.Errorf("only %d bars", len(fresh.Bars))
	}
	for i, b := range fresh.Bars {
		if !(b.Close > 0) || math.IsInf(b.Close, 0) {
			return fmt.Errorf("impossible price %v on %s", b.Close, b.Date)
		}
		if i > 0 && b.Date <= fresh.Bars[i-1].Date {
			return fmt.Errorf("dates out of order at %s", b.Date)
		}
	}
	if !looksDaily(fresh.Bars) {
		return errors.New("not daily bars")
	}
	if Coarse(fresh) {
		return errors.New("prices are rounded too coarsely to analyse")
	}
	// A week's slack: providers differ on the first session and the latest one.
	if first := old.Bars[0].Date; fresh.Bars[0].Date > shiftDate(first, 7) {
		return fmt.Errorf("history would start %s instead of %s", fresh.Bars[0].Date, first)
	}
	if last := old.Last().Date; fresh.Last().Date < shiftDate(last, -7) {
		return fmt.Errorf("history would end %s instead of %s", fresh.Last().Date, last)
	}
	if float64(len(fresh.Bars)) < 0.95*float64(len(old.Bars)) {
		return fmt.Errorf("%d bars instead of %d", len(fresh.Bars), len(old.Bars))
	}
	if !sameMoves(old, fresh) {
		return errors.New("recent prices don't match the cached ones: a different instrument?")
	}
	return nil
}

// sameMoves reports whether two histories describe one instrument, from their
// daily moves over the last shared quarter. Levels may differ (that is what a
// bad join looks like); the moves can't.
func sameMoves(a, b *Series) bool {
	const days = 60
	closes := make(map[string]float64, len(b.Bars))
	for _, x := range b.Bars {
		closes[x.Date] = x.Close
	}
	var size, diff []float64
	for i := len(a.Bars) - 1; i > 0 && len(size) < days; i-- {
		prev, cur := a.Bars[i-1], a.Bars[i]
		p, c := closes[prev.Date], closes[cur.Date]
		if p <= 0 || c <= 0 || prev.Close <= 0 || cur.Close <= 0 {
			continue
		}
		move := math.Log(cur.Close / prev.Close)
		size = append(size, math.Abs(move))
		diff = append(diff, math.Abs(move-math.Log(c/p)))
	}
	if Stub(a) {
		// Too few moves to compare, so the price itself has to agree.
		for _, x := range a.Bars {
			if c := closes[x.Date]; c > 0 && math.Abs(x.Close/c-1) < 0.05 {
				return true
			}
		}
		return false
	}
	return len(size) >= 5 && middle(diff) <= 0.5*middle(size)
}

func shiftDate(date string, days int) string {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return date
	}
	return t.AddDate(0, 0, days).Format(time.DateOnly)
}
