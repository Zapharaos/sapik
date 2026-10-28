package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrResetInvalid is returned for an unknown, expired or used password link.
var ErrResetInvalid = errors.New("this link is invalid or has expired")

// Reset is a link to choose a new password.
type Reset struct {
	// Token is only known when the link is created: the link is /reset/{token}.
	Token     string    `json:"token,omitempty"`
	ExpiresAt time.Time `json:"expiresAt"`
	User      User      `json:"user"`
}

// UserByEmail returns an account by email (case does not matter).
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE email = ?`, strings.TrimSpace(email)))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// CreateReset creates a password link for an account, replacing its previous ones.
func (s *Store) CreateReset(ctx context.Context, userID uuid.UUID, ttl time.Duration) (Reset, error) {
	u, err := s.GetUser(ctx, userID)
	if err != nil {
		return Reset{}, err
	}
	token := NewToken()
	now := time.Now().UTC()
	r := Reset{Token: token, ExpiresAt: now.Add(ttl), User: u}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Reset{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM password_resets WHERE user_id = ?`, userID.String()); err != nil {
		return Reset{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO password_resets (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		HashToken(token), userID.String(), now.Format(time.RFC3339Nano), r.ExpiresAt.Format(time.RFC3339Nano)); err != nil {
		return Reset{}, err
	}
	return r, tx.Commit()
}

// resetUser returns the account of a valid password link.
func resetUser(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, token string) (uuid.UUID, time.Time, error) {
	var userID, expiresAt string
	err := q.QueryRowContext(ctx, `SELECT user_id, expires_at FROM password_resets WHERE token_hash = ?`, HashToken(token)).Scan(&userID, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, time.Time{}, ErrResetInvalid
	}
	if err != nil {
		return uuid.Nil, time.Time{}, err
	}
	expires, _ := time.Parse(time.RFC3339Nano, expiresAt)
	if !time.Now().Before(expires) {
		return uuid.Nil, time.Time{}, ErrResetInvalid
	}
	return uuid.MustParse(userID), expires, nil
}

// CheckReset returns the account a password link is for.
func (s *Store) CheckReset(ctx context.Context, token string) (Reset, error) {
	id, expires, err := resetUser(ctx, s.db, token)
	if err != nil {
		return Reset{}, err
	}
	u, err := s.GetUser(ctx, id)
	if err != nil {
		return Reset{}, err
	}
	return Reset{ExpiresAt: expires, User: u}, nil
}

// ResetPassword sets a new password with a link, which is then used up, and
// signs the account out everywhere.
func (s *Store) ResetPassword(ctx context.Context, token, password string) (User, error) {
	if err := ValidatePassword(password); err != nil {
		return User{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback() }()
	id, _, err := resetUser(ctx, tx, token)
	if err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, id.String()); err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id.String()); err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM password_resets WHERE user_id = ?`, id.String()); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return s.GetUser(ctx, id)
}
