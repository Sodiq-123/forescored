package store

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestSplitSQL(t *testing.T) {
	src := `-- a comment; with a semicolon and it's quoted
CREATE TABLE a (x TEXT DEFAULT 'one;two'); -- trailing; comment
ALTER TABLE a ADD COLUMN IF NOT EXISTS "we;ird" INT;

`
	got := splitSQL(src)
	if len(got) != 2 {
		t.Fatalf("want 2 statements, got %d: %q", len(got), got)
	}
	if !strings.Contains(got[0], "'one;two'") || !strings.Contains(got[1], `"we;ird"`) || strings.Contains(got[0], "comment") {
		t.Fatalf("got %q", got)
	}
}

func TestSchemaFiles(t *testing.T) {
	st, err := schemaStatements()
	if err != nil {
		t.Fatal(err)
	}
	if len(st) < 50 || !strings.HasSuffix(st[0][0], "01_forecasts.sql") {
		t.Fatalf("schema files not loaded in order: %d statements, first from %s", len(st), st[0][0])
	}
	for _, s := range st {
		if strings.HasPrefix(s[1], "CREATE TABLE") && !strings.HasPrefix(s[1], "CREATE TABLE IF NOT EXISTS") {
			t.Errorf("%s: CREATE TABLE without IF NOT EXISTS can't run twice: %.60s", s[0], s[1])
		}
	}
}

// Two programs (say the server and earncheck) may start on a new database at once.
func TestConcurrentFirstStart(t *testing.T) {
	url := TestDatabaseURL(t)
	for _, err := range together(6, func(int) error {
		st, err := Open(context.Background(), url)
		if err != nil {
			return err
		}
		return st.Close()
	}) {
		if err != nil {
			t.Error(err)
		}
	}
}

func TestSchemaRunsAgainOverData(t *testing.T) {
	url := TestDatabaseURL(t)
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	u := testUser(t, st, "a@example.com")
	if err := st.AddWatch(ctx, u, "AAPL"); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if st, err = Open(ctx, url); err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if wl, err := st.Watchlist(ctx, u); err != nil || len(wl) != 1 {
		t.Errorf("after a restart: %v %v", wl, err)
	}
}

// A set started in two places before rounds were unique must not stop the
// server starting, nor lose a decision.
func TestPracticeRoundsBecomeUnique(t *testing.T) {
	url := TestDatabaseURL(t)
	ctx := context.Background()
	st, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	u := testUser(t, st, "twice@example.com")
	if _, err := st.db.Exec(`DROP INDEX practice_rounds_once`); err != nil {
		t.Fatal(err)
	}
	for _, sym := range []string{"A", "B", "C"} {
		if err := addRounds(st, u, 1, 2, sym); err == nil {
			t.Fatal("without the index, ON CONFLICT should be refused")
		}
		for n := 1; n <= 2; n++ {
			if _, err := st.db.Exec(`INSERT INTO practice_rounds(user_id, set_no, n, symbol, day, body, call) VALUES($1,1,$2,$3,'2020-01-02','{}','buy')`, u, n, sym); err != nil {
				t.Fatal(err)
			}
		}
	}
	st.Close()
	for range 2 {
		if st, err = Open(ctx, url); err != nil {
			t.Fatal(err)
		}
		rows, err := st.PracticeRounds(ctx, u)
		if err != nil || len(rows) != 6 {
			t.Fatalf("want all 6 rounds kept, got %d (%v)", len(rows), err)
		}
		for i, r := range rows {
			if r.N != i+1 {
				t.Errorf("round %d is numbered %d", i+1, r.N)
			}
		}
		if err := addRounds(st, u, 1, 2, "D"); !errors.Is(err, ErrPracticeSetExists) {
			t.Errorf("the same set was stored again: %v", err)
		}
		st.Close()
	}
}

func addRounds(st *Store, uid int64, set, n int, sym string) error {
	var rs []PracticeRound
	for i := range n {
		rs = append(rs, PracticeRound{Set: set, N: i + 1, Symbol: sym, Day: "2020-01-02", Body: []byte(`{}`)})
	}
	return st.AddPracticeSet(context.Background(), uid, rs)
}

func TestPracticeSetStoredOnce(t *testing.T) {
	st := OpenTest(t)
	u := testUser(t, st, "race@example.com")
	made := 0
	for _, err := range together(6, func(i int) error { return addRounds(st, u, 1, 10, string(rune('A'+i))) }) {
		if err == nil {
			made++
		} else if !errors.Is(err, ErrPracticeSetExists) {
			t.Error(err)
		}
	}
	rows, err := st.PracticeRounds(context.Background(), u)
	if err != nil || made != 1 || len(rows) != 10 {
		t.Fatalf("%d of 6 stored the set, %d rounds (%v)", made, len(rows), err)
	}
	for _, r := range rows {
		if r.Symbol != rows[0].Symbol {
			t.Fatal("two sets were mixed")
		}
	}
}
