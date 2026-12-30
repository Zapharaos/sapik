package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Store persists users, invitations and sessions.
type Store struct {
	db *sql.DB
	// SessionTTL is how long a session lasts without being used.
	SessionTTL time.Duration
	// Cipher encrypts the secrets stored (no key by default: they are refused).
	Cipher Cipher
}

// NewStore creates an auth store.
func NewStore(db *sql.DB, sessionTTL time.Duration) *Store {
	return &Store{db: db, SessionTTL: sessionTTL}
}

const userColumns = `id, email, name, admin, disabled, password_hash <> '',
	EXISTS (SELECT 1 FROM user_two_factor t WHERE t.user_id = users.id AND t.enabled_at <> ''),
	(SELECT COUNT(*) FROM recovery_codes c WHERE c.user_id = users.id),
	EXISTS (SELECT 1 FROM user_identities i WHERE i.user_id = users.id
		AND i.issuer = (SELECT json_extract(value, '$.issuer') FROM app_settings WHERE key = '` + ssoKey + `')), created_at`

func scanUser(row interface{ Scan(...any) error }, extra ...any) (User, error) {
	var u User
	var id, createdAt string
	if err := row.Scan(append([]any{&id, &u.Email, &u.Name, &u.Admin, &u.Disabled, &u.HasPassword, &u.TwoFactor, &u.RecoveryCodes, &u.SSO, &createdAt}, extra...)...); err != nil {
		return User{}, err
	}
	u.ID = uuid.MustParse(id)
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	return u, nil
}

// CountUsers returns the number of accounts.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// GetUser returns an account by ID.
func (s *Store) GetUser(ctx context.Context, id uuid.UUID) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id.String()))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// ListUsers returns every account, oldest first.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+userColumns+` FROM users ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	return list, rows.Err()
}

// Authenticate returns the account matching an email and password.
func (s *Store) Authenticate(ctx context.Context, email, password string) (User, error) {
	var hash string
	u, err := scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+`, password_hash FROM users WHERE email = ?`,
		strings.ToLower(strings.TrimSpace(email))), &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return User{}, err
	}
	if !checkPassword(hash, password) {
		return User{}, ErrInvalidCredentials
	}
	return u, nil
}

// CheckPassword tells whether a password is the one of an account.
func (s *Store) CheckPassword(ctx context.Context, id uuid.UUID, password string) error {
	var hash string
	if err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = ?`, id.String()).Scan(&hash); err != nil {
		return err
	}
	if !checkPassword(hash, password) {
		return ErrInvalidCredentials
	}
	return nil
}

// SetAccess makes an account an administrator or not, and enables or disables
// it (then signed out everywhere); nil leaves as is. An active administrator always remains.
func (s *Store) SetAccess(ctx context.Context, id uuid.UUID, admin, disabled *bool) (User, error) {
	if _, err := s.GetUser(ctx, id); err != nil {
		return User{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET admin = COALESCE(?, admin), disabled = COALESCE(?, disabled) WHERE id = ?`, admin, disabled, id.String()); err != nil {
		return User{}, err
	}
	var admins int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE admin = 1 AND disabled = 0`).Scan(&admins); err != nil {
		return User{}, err
	}
	if admins == 0 {
		return User{}, ErrLastAdmin
	}
	if disabled != nil && *disabled {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id.String()); err != nil {
			return User{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return s.GetUser(ctx, id)
}

// UpdateName renames an account.
func (s *Store) UpdateName(ctx context.Context, id uuid.UUID, name string) (User, error) {
	if _, err := s.db.ExecContext(ctx, `UPDATE users SET name = ? WHERE id = ?`, name, id.String()); err != nil {
		return User{}, err
	}
	return s.GetUser(ctx, id)
}

// ChangePassword replaces the password of an account after checking the
// current one, and signs out its other sessions.
func (s *Store) ChangePassword(ctx context.Context, session Session, current, next string) error {
	if session.User == nil {
		return ErrNotFound
	}
	if err := s.CheckPassword(ctx, session.User.ID, current); err != nil {
		return err
	}
	if err := ValidatePassword(next); err != nil {
		return err
	}
	newHash, err := HashPassword(next)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, newHash, session.User.ID.String()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, session.User.ID.String(), session.hash); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateInvite creates an invitation, returned with its token (shown once).
func (s *Store) CreateInvite(ctx context.Context, createdBy *uuid.UUID, note string, admin bool, ttl time.Duration) (Invite, error) {
	now := time.Now().UTC()
	inv := Invite{ID: uuid.New(), Note: strings.TrimSpace(note), Admin: admin, CreatedAt: now, ExpiresAt: now.Add(ttl), Token: NewToken()}
	var by any
	if createdBy != nil {
		by = createdBy.String()
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO invites (id, token_hash, note, admin, created_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		inv.ID.String(), HashToken(inv.Token), inv.Note, inv.Admin, by, inv.CreatedAt.Format(time.RFC3339Nano), inv.ExpiresAt.Format(time.RFC3339Nano))
	return inv, err
}

const inviteColumns = `i.id, i.note, i.admin, i.created_at, i.expires_at, i.used_at, COALESCE(u.name, '')`

func scanInvite(row interface{ Scan(...any) error }) (Invite, error) {
	var inv Invite
	var id, createdAt, expiresAt string
	if err := row.Scan(&id, &inv.Note, &inv.Admin, &createdAt, &expiresAt, &inv.UsedAt, &inv.UsedBy); err != nil {
		return Invite{}, err
	}
	inv.ID = uuid.MustParse(id)
	inv.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	inv.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expiresAt)
	return inv, nil
}

// Invite returns a usable invitation by its token.
func (s *Store) Invite(ctx context.Context, token string) (Invite, error) {
	inv, err := scanInvite(s.db.QueryRowContext(ctx, `SELECT `+inviteColumns+` FROM invites i LEFT JOIN users u ON u.id = i.used_by
		WHERE i.token_hash = ?`, HashToken(token)))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !inv.Valid(time.Now())) {
		return Invite{}, ErrInviteInvalid
	}
	if err != nil {
		return Invite{}, err
	}
	settings, err := s.SignupSettings(ctx)
	if err == nil && !settings.Signup && !inv.Admin {
		err = ErrSignupClosed
	}
	return inv, err
}

// ListInvites returns the invitations, most recent first.
func (s *Store) ListInvites(ctx context.Context) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+inviteColumns+` FROM invites i LEFT JOIN users u ON u.id = i.used_by
		WHERE i.admin = 0 ORDER BY i.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Invite{}
	for rows.Next() {
		inv, err := scanInvite(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, inv)
	}
	return list, rows.Err()
}

// DeleteInvite removes an invitation (it can no longer be used).
func (s *Store) DeleteInvite(ctx context.Context, id uuid.UUID) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM invites WHERE id = ?`, id.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteUnusedAdminInvites removes the first-start invitations not used yet.
func (s *Store) DeleteUnusedAdminInvites(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM invites WHERE admin = 1 AND used_at = ''`)
	return err
}

// Signup creates an account with an invitation, which is then used up.
func (s *Store) Signup(ctx context.Context, in SignupInput) (User, error) {
	if _, err := s.Invite(ctx, in.Token); err != nil {
		return User{}, err
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return User{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var inviteID, expiresAt, usedAt string
	var admin bool
	err = tx.QueryRowContext(ctx, `SELECT id, admin, expires_at, used_at FROM invites WHERE token_hash = ?`, HashToken(in.Token)).
		Scan(&inviteID, &admin, &expiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrInviteInvalid
	}
	if err != nil {
		return User{}, err
	}
	if expires, _ := time.Parse(time.RFC3339Nano, expiresAt); usedAt != "" || !time.Now().Before(expires) {
		return User{}, ErrInviteInvalid
	}

	var taken int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE email = ?`, in.Email).Scan(&taken); err != nil {
		return User{}, err
	}
	if taken > 0 {
		return User{}, ErrEmailTaken
	}

	now := time.Now().UTC()
	u := User{ID: uuid.New(), Email: in.Email, Name: in.Name, Admin: admin, HasPassword: true, CreatedAt: now}
	if _, err := tx.ExecContext(ctx, `INSERT INTO users (id, email, name, password_hash, admin, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		u.ID.String(), u.Email, u.Name, hash, u.Admin, now.Format(time.RFC3339Nano)); err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE invites SET used_by = ?, used_at = ? WHERE id = ?`,
		u.ID.String(), now.Format(time.RFC3339), inviteID); err != nil {
		return User{}, err
	}
	return u, tx.Commit()
}

// NewSession opens a session, for an account (nil for links only) and the
// participants it already acts as. It returns the cookie token.
func (s *Store) NewSession(ctx context.Context, userID *uuid.UUID, participants []uuid.UUID) (string, error) {
	token := NewToken()
	hash := HashToken(token)
	now := time.Now().UTC()
	var user any
	if userID != nil {
		user = userID.String()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		hash, user, now.Format(time.RFC3339Nano), now.Add(s.SessionTTL).Format(time.RFC3339Nano)); err != nil {
		return "", err
	}
	for _, p := range participants {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO session_participants (session_hash, participant_id) VALUES (?, ?)`, hash, p.String()); err != nil {
			return "", err
		}
	}
	return token, tx.Commit()
}

// Session returns the session of a cookie token, extending it when it was
// last extended more than a day ago.
func (s *Store) Session(ctx context.Context, token string) (Session, error) {
	hash := HashToken(token)
	var userID sql.NullString
	var expiresAt string
	err := s.db.QueryRowContext(ctx, `SELECT user_id, expires_at FROM sessions WHERE token_hash = ?`, hash).Scan(&userID, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, err
	}
	now := time.Now().UTC()
	expires, _ := time.Parse(time.RFC3339Nano, expiresAt)
	if !now.Before(expires) {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash)
		return Session{}, ErrNotFound
	}

	session := Session{hash: hash, ExpiresAt: expires, Participants: []uuid.UUID{}}
	if userID.Valid {
		u, err := s.GetUser(ctx, uuid.MustParse(userID.String))
		if err != nil {
			return Session{}, err
		}
		if u.Disabled {
			return Session{}, ErrNotFound
		}
		session.User = &u
	}

	rows, err := s.db.QueryContext(ctx, `SELECT participant_id FROM session_participants WHERE session_hash = ?`, hash)
	if err != nil {
		return Session{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return Session{}, err
		}
		session.Participants = append(session.Participants, uuid.MustParse(id))
	}
	if err := rows.Err(); err != nil {
		return Session{}, err
	}

	if next := now.Add(s.SessionTTL); next.Sub(expires) > 24*time.Hour {
		if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET expires_at = ? WHERE token_hash = ?`, next.Format(time.RFC3339Nano), hash); err == nil {
			session.ExpiresAt = next
			session.Renewed = true
		}
	}
	return session, nil
}

// AddParticipant lets a session act as a participant (after opening their link).
func (s *Store) AddParticipant(ctx context.Context, session Session, participantID uuid.UUID) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO session_participants (session_hash, participant_id) VALUES (?, ?)`,
		session.hash, participantID.String())
	return err
}

// DeleteSession signs a session out.
func (s *Store) DeleteSession(ctx context.Context, session Session) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, session.hash)
	return err
}

// DeleteExpiredSessions removes the sessions past their expiry.
func (s *Store) DeleteExpiredSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}
