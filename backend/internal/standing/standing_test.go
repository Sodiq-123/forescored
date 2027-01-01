package standing

import (
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/store"
)

func test(sym string, p float64) engine.Test {
	return engine.Test{Symbol: sym, Horizon: "1d", AsOf: "2026-12-30", Skill: 0.01, AUC: 0.55, P: p, Periods: 500}
}

func keeper(t *testing.T, st *store.Store, assets int) *Keeper {
	t.Helper()
	k := &Keeper{Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for i := range assets {
		k.Family = append(k.Family, fmt.Sprint("F", i))
	}
	if err := k.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestEveryPageReadsOneStanding(t *testing.T) {
	st := store.OpenTest(t)
	k := keeper(t, st, 100)

	// Before the family has been tested, a result has to survive the count of
	// every test there could be.
	if s := k.Standing(test("F0", 0.0004)); s.Status != "weak" || s.Family != 400 {
		t.Errorf("before the others are tested: %+v", s)
	}
	for i := range 100 {
		p := (float64(i) + 0.5) / 100
		if i == 0 {
			p = 0.0004
		}
		k.Record([]engine.Test{test(fmt.Sprint("F", i), p)})
	}
	if s := k.Standing(test("F0", 0.0004)); s.Status != "weak" {
		t.Errorf("a status changed before the family was judged: %+v", s)
	}
	if err := k.JudgeAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s := k.Standing(test("F0", 0.9)); s.Status != "validated" || s.Family != 100 {
		t.Errorf("fresh numbers on a page must not change the status judged today: %+v", s)
	}

	// An asset outside the family is judged against it and itself.
	if s := k.Standing(test("OUT", 0.0004)); s.Status != "validated" || s.Family != 101 {
		t.Errorf("outside the family: %+v", s)
	}
	if s := k.Standing(test("OUT", 0.02)); s.Status != "weak" {
		t.Errorf("p=0.02 among 101 tests: %+v", s)
	}
	k.Record([]engine.Test{test("OUT", 0.02)})

	// It all survives a restart.
	again := keeper(t, st, 100)
	if a, b := again.Standing(test("F0", 0.5)), again.Standing(test("OUT", 0.5)); a.Status != "validated" || b.Status != "weak" || again.Size() != 100 {
		t.Errorf("after a restart: %+v, %+v, %d tests", a, b, again.Size())
	}
}

// What passed by an older method's rules isn't proven by today's.
func TestOlderMethodsStandingIsNotLoaded(t *testing.T) {
	st := store.OpenTest(t)
	keeper(t, st, 100).Record([]engine.Test{test("F0", 0.0000001)})
	if s := keeper(t, st, 100).Standing(test("F0", 0.5)); s.Status != "validated" {
		t.Fatalf("today's own standing was lost: %+v", s)
	}
	if _, err := st.DB().ExecContext(t.Context(), `UPDATE direction_tests SET method = $1`, engine.Method-1); err != nil {
		t.Fatal(err)
	}
	if s := keeper(t, st, 100).Standing(test("F0", 0.5)); s.Status != "no_edge" {
		t.Errorf("an older method's standing was kept: %+v", s)
	}
}
