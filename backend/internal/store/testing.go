package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"
)

// OpenTest opens a store on its own empty schema inside the test database
// (TEST_DATABASE_URL, default the local market_oracle_test database) and
// drops the schema when the test ends. Tests never share tables, so packages
// and parallel tests can't disturb each other. It skips the test when
// Postgres isn't reachable.
func OpenTest(t testing.TB) *Store {
	t.Helper()
	st, err := Open(context.Background(), TestDatabaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// TestDatabaseURL creates an empty schema for one test and returns a
// connection URL that uses it, for tests that start the whole program.
func TestDatabaseURL(t testing.TB) string {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		base = "postgres://localhost:5432/market_oracle_test?sslmode=disable"
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("TEST_DATABASE_URL: %v", err)
	}
	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	if err := admin.Ping(); err != nil {
		t.Skipf("Postgres test database unavailable (%v); set TEST_DATABASE_URL", err)
	}
	schema := "test_" + strings.ToLower(rand.Text())
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}
