package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// refetchPrices lists cached price histories that may hold two providers'
// prices joined at different levels (a crash that never happened), or that are
// stubs of a few bars, left when a delisting wiped out the history. With apply it
// downloads each one again and replaces the cached copy when the new one is
// sound; without it, nothing is downloaded or changed.
func refetchPrices(ctx context.Context, stdout io.Writer, cache *store.PriceCache, mkt *market.Service, apply bool) error {
	symbols, err := cache.Symbols(ctx)
	if err != nil {
		return fmt.Errorf("list cached prices: %w", err)
	}
	var suspects, replaced, stubs, lost int
	for _, sym := range symbols {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		old, _ := cache.Get(sym, 0)
		if old == nil {
			fmt.Fprintf(stdout, "%-16s unreadable, skipped\n", sym)
			continue
		}
		why := market.Suspect(old)
		if why == "" {
			continue
		}
		suspects++
		stub := market.Stub(old)
		if stub {
			stubs++
		}
		fmt.Fprintf(stdout, "%-16s %-10s %6d bars from %s: %s\n", sym, old.Meta.Provider, len(old.Bars), old.Bars[0].Date, why)
		if !apply {
			continue
		}
		fresh, err := mkt.Refetch(ctx, sym, old)
		if errors.Is(err, market.ErrRateLimited) {
			return fmt.Errorf("stopped at %s after replacing %d: %w; run it again in an hour", sym, replaced, err)
		}
		if stub && errors.Is(err, market.ErrNotFound) {
			lost++
			fmt.Fprintf(stdout, "%-16s left as it is, its history is gone: %s\n", "", oneLine(err))
			continue
		}
		if err != nil {
			fmt.Fprintf(stdout, "%-16s left as it is: %s\n", "", oneLine(err))
			continue
		}
		replaced++
		verdict := "nothing suspect now"
		if again := market.Suspect(fresh); again == why {
			verdict = "same jump: it was real"
		} else if again != "" {
			verdict = "now " + again
		}
		fmt.Fprintf(stdout, "%-16s replaced: %s, %d bars from %s; %s\n", "", fresh.Meta.Provider, len(fresh.Bars), fresh.Bars[0].Date, verdict)
	}
	fmt.Fprintf(stdout, "\n%d series checked, %d listed (%d of them stubs), %d replaced\n", len(symbols), suspects, stubs, replaced)
	if lost > 0 {
		fmt.Fprintf(stdout, "%d stubs have no history left at any free provider. Models, rankings and practice skip them.\n", lost)
	}
	if !apply && suspects > 0 {
		fmt.Fprintln(stdout, "Nothing was changed. Add -apply to download them again.")
	}
	return nil
}

// oneLine puts the errors of several providers on one line.
func oneLine(err error) string { return strings.ReplaceAll(err.Error(), "\n", "; ") }
