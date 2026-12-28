package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/sodiq/financial-market/backend/internal/auth"
)

// MaxInviteRequests caps the requests waiting for an answer: anyone can add
// one, so without a cap the table could be flooded.
const MaxInviteRequests = 500

// RequestInviteDays is how long an invite sent to someone who asked lasts.
const RequestInviteDays = 14

var ErrInviteRequestsFull = errors.New("the waiting list is full right now; please try again in a few days")

// InviteRequest is someone who asked for an invite.
type InviteRequest struct {
	ID        int64      `json:"id"`
	Email     string     `json:"email"`
	CreatedAt time.Time  `json:"createdAt"`
	InvitedAt *time.Time `json:"invitedAt"`
}

// AddInviteRequest records that someone wants an invite. An address that has
// already asked, or already has an account, changes nothing and is no error,
// except that asking again once an invite has run out counts as waiting again.
// A full list refuses every address alike, so the answer never says which
// addresses are known.
func (s *Store) AddInviteRequest(ctx context.Context, email string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// One at a time, so the cap holds and a sign-up in progress is seen.
	if _, err := tx.ExecContext(ctx, `LOCK TABLE invite_requests IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return err
	}
	var waiting int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM invite_requests WHERE invited_at IS NULL`).Scan(&waiting); err != nil {
		return err
	}
	if waiting >= MaxInviteRequests {
		return ErrInviteRequestsFull
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO invite_requests(email) SELECT $1::text
		WHERE NOT EXISTS (SELECT 1 FROM users WHERE lower(email) = $1)
		ON CONFLICT (lower(email)) DO UPDATE SET invited_at = NULL, created_at = now()
		WHERE invite_requests.invited_at < now() - make_interval(days => $2)`, NormEmail(email), RequestInviteDays); err != nil {
		return err
	}
	return tx.Commit()
}

// InviteRequests lists up to 500 requests, newest first. When there are more,
// the ones already invited are left out before any still waiting.
func (s *Store) InviteRequests(ctx context.Context) ([]InviteRequest, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, email, created_at, invited_at FROM
		(SELECT * FROM invite_requests ORDER BY invited_at IS NOT NULL, id DESC LIMIT 500) r ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InviteRequest{}
	for rows.Next() {
		var x InviteRequest
		if err := rows.Scan(&x.ID, &x.Email, &x.CreatedAt, &x.InvitedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// InviteRequester creates a single-use member invite for the person behind a
// request, marks the request invited and returns their email. The invite's
// note names the request, not the person.
func (s *Store) InviteRequester(ctx context.Context, id int64, hash []byte, expires time.Time, by int64) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var email string
	err = tx.QueryRowContext(ctx, `UPDATE invite_requests SET invited_at = now() WHERE id = $1 RETURNING email`, id).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if _, err := createInvite(ctx, tx, hash, fmt.Sprintf("Invite request %d", id), auth.RoleMember, 1, expires, by); err != nil {
		return "", err
	}
	return email, tx.Commit()
}

func (s *Store) DeleteInviteRequest(ctx context.Context, id int64) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM invite_requests WHERE id = $1`, id))
}

// dropInviteRequest deletes the request made with an account's address, if any.
func dropInviteRequest(ctx context.Context, tx *sql.Tx, uid int64) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM invite_requests WHERE lower(email) = (SELECT lower(email) FROM users WHERE id = $1)`, uid)
	return err
}
