// Package standing keeps one table of every test the app runs of whether a
// model beats guessing at an asset's direction, and judges them together, so a
// result that luck alone would produce among so many is never called proven.
// Asset pages, saved forecasts, scans, watchlists and practice all read the
// status from here.
package standing

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/store"
)

// Store is the part of store.Store it needs.
type Store interface {
	DirectionTests(ctx context.Context) ([]store.JudgedTest, error)
	SaveDirectionTests(ctx context.Context, tests []store.JudgedTest) error
}

const horizons = 4

type key struct{ symbol, horizon string }

// Keeper implements engine.Judge.
//
// A status is set when an asset is first tested and then only by JudgeAll,
// which the daily run calls once it has tested every asset. In between, a
// page analysed again says the same thing whatever its fresh numbers are.
type Keeper struct {
	Store  Store
	Family []string // the assets of the public record: the family every test is judged in
	Log    *slog.Logger

	mu       sync.RWMutex
	inFamily map[string]bool
	tests    map[key]store.JudgedTest
}

// Load reads the table. Call it before anything else.
func (k *Keeper) Load(ctx context.Context) error {
	saved, err := k.Store.DirectionTests(ctx)
	k.mu.Lock()
	defer k.mu.Unlock()
	k.inFamily, k.tests = map[string]bool{}, map[key]store.JudgedTest{}
	for _, s := range k.Family {
		k.inFamily[s] = true
	}
	for _, t := range saved {
		k.tests[key{t.Symbol, t.Horizon}] = t
	}
	return err
}

// Size implements engine.Judge.
func (k *Keeper) Size() int {
	k.mu.RLock()
	defer k.mu.RUnlock()
	family, whole := k.family()
	if !whole {
		return horizons * len(k.Family)
	}
	return countable(family)
}

// Standing implements engine.Judge.
func (k *Keeper) Standing(t engine.Test) engine.Standing {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if was, ok := k.tests[key{t.Symbol, t.Horizon}]; ok {
		return was.Standing
	}
	return k.judgeNew(t)
}

// Record implements engine.Judge. New numbers don't change a status.
func (k *Keeper) Record(tests []engine.Test) {
	k.mu.Lock()
	var changed []store.JudgedTest
	for _, t := range tests {
		id := key{t.Symbol, t.Horizon}
		was, ok := k.tests[id]
		if !ok {
			was.Standing, was.At = k.judgeNew(t), time.Now().UTC()
		}
		was.Test = t
		changed = append(changed, was)
	}
	// Only now, so an asset's horizons are each judged against the others' tests.
	for _, t := range changed {
		k.tests[key{t.Symbol, t.Horizon}] = t
	}
	k.mu.Unlock()
	k.save(changed)
}

// JudgeAll judges the whole family again on the latest numbers, and every
// other asset against the family plus itself.
func (k *Keeper) JudgeAll(ctx context.Context) error {
	k.mu.Lock()
	now := time.Now().UTC()
	family, whole := k.family()
	if whole {
		for i, s := range engine.JudgeFamily(family, k.was) {
			id := key{family[i].Symbol, family[i].Horizon}
			k.tests[id] = store.JudgedTest{Test: family[i], Standing: s, At: now}
		}
		for id, t := range k.tests {
			if !k.inFamily[id.symbol] {
				k.tests[id] = store.JudgedTest{Test: t.Test, Standing: k.against(family, t.Test), At: now}
			}
		}
	}
	all := make([]store.JudgedTest, 0, len(k.tests))
	counts := map[string]int{}
	for _, t := range k.tests {
		all = append(all, t)
		counts[t.Status]++
	}
	k.mu.Unlock()
	if !whole {
		k.Log.Warn("direction tests not judged: too few assets have been tested", "tests", len(family))
		return nil
	}
	k.Log.Info("direction tests judged together", "family", countable(family), "proven", counts["validated"], "weak", counts["weak"], "not proven", counts["no_edge"])
	return k.Store.SaveDirectionTests(ctx, all)
}

// family lists the family's tests, and whether nearly all of its assets have
// been tested. Until then the tests can't be counted by looking at them.
func (k *Keeper) family() (tests []engine.Test, whole bool) {
	assets := map[string]bool{}
	for _, t := range k.tests {
		if k.inFamily[t.Symbol] {
			tests = append(tests, t.Test)
			assets[t.Symbol] = true
		}
	}
	return tests, 10*len(assets) >= 9*len(k.Family)
}

func (k *Keeper) was(t engine.Test) string { return k.tests[key{t.Symbol, t.Horizon}].Status }

func (k *Keeper) judgeNew(t engine.Test) engine.Standing {
	family, whole := k.family()
	if !whole {
		return engine.JudgeAlone(t, horizons*len(k.Family))
	}
	return k.against(family, t)
}

func (k *Keeper) against(family []engine.Test, t engine.Test) engine.Standing {
	all := append([]engine.Test{t}, family...)
	return engine.JudgeFamily(all, k.was)[0]
}

func (k *Keeper) save(tests []store.JudgedTest) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := k.Store.SaveDirectionTests(ctx, tests); err != nil {
		k.Log.Warn("saving direction tests", "err", err)
	}
}

func countable(tests []engine.Test) int {
	n := 0
	for _, t := range tests {
		if t.Countable() {
			n++
		}
	}
	return n
}
