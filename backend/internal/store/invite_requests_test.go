package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/auth"
)

func requests(t *testing.T, st *Store) []InviteRequest {
	t.Helper()
	rs, err := st.InviteRequests(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

func TestInviteRequests(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	admin := testUser(t, st, "admin@example.com")
	for _, e := range []string{"a@example.com", " A@Example.com ", "ADMIN@example.com", "b@example.com"} {
		if err := st.AddInviteRequest(ctx, e); err != nil {
			t.Fatalf("%q: %v", e, err)
		}
	}
	rs := requests(t, st)
	if len(rs) != 2 || rs[0].Email != "b@example.com" || rs[1].Email != "a@example.com" || rs[1].InvitedAt != nil {
		t.Fatalf("want b then a, once each and no account holders: %+v", rs)
	}

	_, hash, _ := auth.NewToken()
	email, err := st.InviteRequester(ctx, rs[1].ID, hash, time.Now().Add(time.Hour), admin)
	if err != nil || email != "a@example.com" {
		t.Fatalf("invite: %q %v", email, err)
	}
	if rs = requests(t, st); rs[1].InvitedAt == nil || rs[0].InvitedAt != nil {
		t.Errorf("only a was invited: %+v", rs)
	}
	// Asking again changes nothing while the invite works, and counts as
	// waiting again once it has run out.
	again := func(age string) *time.Time {
		t.Helper()
		if _, err := st.db.ExecContext(ctx, `UPDATE invite_requests SET invited_at = now() - $1::interval WHERE email = 'a@example.com'`, age); err != nil {
			t.Fatal(err)
		}
		if err := st.AddInviteRequest(ctx, "A@example.com"); err != nil {
			t.Fatal(err)
		}
		return requests(t, st)[1].InvitedAt
	}
	if again("13 days") == nil {
		t.Error("a working invite was forgotten")
	}
	if again("15 days") != nil {
		t.Error("asking after the invite ran out should count as waiting")
	}
	if _, err := st.InviteRequester(ctx, 999, hash, time.Now().Add(time.Hour), admin); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such request: %v", err)
	}
	if err := st.DeleteInviteRequest(ctx, rs[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteInviteRequest(ctx, rs[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}

	// A sign-up that fails leaves the request; one that works removes it.
	if _, err := st.CreateAccount(ctx, Signup{Email: "a@example.com", PasswordHash: "x", InviteHash: []byte("no such code")}); !errors.Is(err, ErrInviteInvalid) {
		t.Fatal(err)
	}
	if rs = requests(t, st); len(rs) != 1 {
		t.Errorf("request lost by a failed sign-up: %+v", rs)
	}
	if _, err := st.CreateAccount(ctx, Signup{Email: "A@example.com", PasswordHash: "x", InviteHash: hash}); err != nil {
		t.Fatal(err)
	}
	if rs = requests(t, st); len(rs) != 0 {
		t.Errorf("request outlived the sign-up: %+v", rs)
	}
}

func TestDeleteUserRemovesInviteRequest(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	u := testUser(t, st, "old@example.com")
	for _, e := range []string{"new@example.com", "other@example.com"} {
		if err := st.AddInviteRequest(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	// The account moves to an address that had asked.
	if err := st.UpdateAccount(ctx, u, "", "new@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	if rs := requests(t, st); len(rs) != 1 || rs[0].Email != "other@example.com" {
		t.Errorf("want only the other person's request: %+v", rs)
	}
}

func TestInviteRequestCapHoldsUnderConcurrency(t *testing.T) {
	st := OpenTest(t)
	ctx := context.Background()
	testUser(t, st, "member@example.com")
	if _, err := st.db.Exec(`INSERT INTO invite_requests(email) SELECT 'p' || n || '@example.com' FROM generate_series(1, $1::int) n`, MaxInviteRequests-3); err != nil {
		t.Fatal(err)
	}
	errs := together(8, func(i int) error {
		return st.AddInviteRequest(ctx, string(rune('a'+i))+"@example.com")
	})
	if n := succeeded(t, errs, ErrInviteRequestsFull); n != 3 {
		t.Errorf("%d got in, want 3", n)
	}
	// A full list answers known and unknown addresses alike.
	for _, e := range []string{"p1@example.com", "member@example.com", "new@example.com"} {
		if err := st.AddInviteRequest(ctx, e); !errors.Is(err, ErrInviteRequestsFull) {
			t.Errorf("%s: %v", e, err)
		}
	}
	// Answering some makes room.
	if _, err := st.db.Exec(`UPDATE invite_requests SET invited_at = now() WHERE email = 'p1@example.com'`); err != nil {
		t.Fatal(err)
	}
	if err := st.AddInviteRequest(ctx, "new@example.com"); err != nil {
		t.Error(err)
	}
	// Over 500 rows, the invited one is what the list leaves out.
	rs := requests(t, st)
	if len(rs) != 500 || rs[0].Email != "new@example.com" {
		t.Fatalf("%d listed, first %+v", len(rs), rs[0])
	}
	for _, r := range rs {
		if r.InvitedAt != nil {
			t.Errorf("an invited request pushed out a waiting one: %+v", r)
		}
	}
}

func TestOldInviteRequestsAreDeleted(t *testing.T) {
	ctx := context.Background()
	st := OpenTest(t)
	for _, q := range []string{
		`('old@example.com', now() - interval '7 months', NULL)`,
		`('new@example.com', now() - interval '5 months', NULL)`,
		`('invited-long-ago@example.com', now() - interval '9 months', now() - interval '7 months')`,
		`('invited-lately@example.com', now() - interval '9 months', now() - interval '1 month')`,
	} {
		if _, err := st.db.ExecContext(ctx, `INSERT INTO invite_requests(email, created_at, invited_at) VALUES `+q); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.PurgeExpired(ctx); err != nil {
		t.Fatal(err)
	}
	left, err := st.InviteRequests(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 2 || left[0].Email != "invited-lately@example.com" || left[1].Email != "new@example.com" {
		t.Errorf("left: %+v", left)
	}
}
