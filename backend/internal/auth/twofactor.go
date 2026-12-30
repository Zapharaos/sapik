package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/totp"
	"github.com/google/uuid"
)

var (
	// ErrCodeInvalid is returned for a wrong or already used code.
	ErrCodeInvalid = errors.New("invalid code")
	// ErrTwoFactorEnabled is returned when setting up an authenticator app twice.
	ErrTwoFactorEnabled = errors.New("two-factor authentication is already enabled")
	// ErrTwoFactorNotStarted is returned when confirming a setup that was not started.
	ErrTwoFactorNotStarted = errors.New("start the setup of two-factor authentication first")
)

const (
	recoveryCodeCount = 10
	// recoveryCodeLength gives 75 random bits (base32): a plain hash is enough to store it.
	recoveryCodeLength = 15
)

// TwoFactorSetup is the secret to add to an authenticator app.
type TwoFactorSetup struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"`
	// QRCode is the URI as a PNG in a data: URI, made here: no third party sees the secret.
	QRCode string `json:"qrCode"`
}

func twoFactorOwner(userID uuid.UUID) string { return "totp:" + userID.String() }

// BeginTwoFactor makes a secret for an account, unused until EnableTwoFactor.
func (s *Store) BeginTwoFactor(ctx context.Context, u User) (TwoFactorSetup, error) {
	secret, err := totp.GenerateSecret()
	if err != nil {
		return TwoFactorSetup{}, err
	}
	encrypted, err := s.Cipher.encrypt(secret, twoFactorOwner(u.ID))
	if err != nil {
		return TwoFactorSetup{}, err
	}
	saved, err := affected(s.db.ExecContext(ctx, `INSERT INTO user_two_factor (user_id, secret) VALUES (?, ?)
		ON CONFLICT (user_id) DO UPDATE SET secret = excluded.secret, last_step = 0 WHERE enabled_at = ''`, u.ID.String(), encrypted))
	if err != nil {
		return TwoFactorSetup{}, err
	}
	if !saved {
		return TwoFactorSetup{}, ErrTwoFactorEnabled
	}
	uri := totp.URI("Sapik", u.Email, secret)
	qr, err := totp.QRCodeDataURI(uri)
	return TwoFactorSetup{Secret: secret, URI: uri, QRCode: qr}, err
}

// EnableTwoFactor turns two-factor authentication on once the app gives a
// right code, and returns the recovery codes (shown once).
func (s *Store) EnableTwoFactor(ctx context.Context, userID uuid.UUID, code string) ([]string, error) {
	encrypted, step, err := s.matchCode(ctx, userID, code, false)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// Matching the secret: another setup may have replaced the one the code was checked with.
	enabled, err := affected(tx.ExecContext(ctx, `UPDATE user_two_factor SET enabled_at = ?, last_step = ? WHERE user_id = ? AND secret = ? AND enabled_at = ''`,
		time.Now().UTC().Format(time.RFC3339), step, userID.String(), encrypted))
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, ErrTwoFactorNotStarted
	}
	codes, err := replaceRecoveryCodes(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	return codes, tx.Commit()
}

// CheckSecondFactor accepts, once each, a code of the authenticator app or a recovery code.
func (s *Store) CheckSecondFactor(ctx context.Context, userID uuid.UUID, code string) error {
	var accepted bool
	var err error
	if recovery := normalizeRecoveryCode(code); len(recovery) == recoveryCodeLength {
		accepted, err = affected(s.db.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?`, userID.String(), HashToken(recovery)))
	} else {
		var step int64
		if _, step, err = s.matchCode(ctx, userID, code, true); err != nil {
			return err
		}
		accepted, err = affected(s.db.ExecContext(ctx, `UPDATE user_two_factor SET last_step = ? WHERE user_id = ? AND last_step < ?`, step, userID.String(), step))
	}
	if err == nil && !accepted {
		return ErrCodeInvalid
	}
	return err
}

// matchCode checks a code against the secret of an account, enabled or pending.
func (s *Store) matchCode(ctx context.Context, userID uuid.UUID, code string, enabled bool) (encrypted []byte, step int64, err error) {
	var lastStep int64
	err = s.db.QueryRowContext(ctx, `SELECT secret, last_step FROM user_two_factor WHERE user_id = ? AND (enabled_at <> '') = ?`, userID.String(), enabled).
		Scan(&encrypted, &lastStep)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, ErrTwoFactorNotStarted
	}
	if err != nil {
		return nil, 0, err
	}
	secret, err := s.Cipher.decrypt(encrypted, twoFactorOwner(userID))
	if err != nil {
		return nil, 0, err
	}
	step, ok := totp.Validate(secret, code, time.Now(), lastStep)
	if !ok {
		return nil, 0, ErrCodeInvalid
	}
	return encrypted, step, nil
}

// RenewRecoveryCodes replaces the recovery codes of an account.
func (s *Store) RenewRecoveryCodes(ctx context.Context, userID uuid.UUID) ([]string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	codes, err := replaceRecoveryCodes(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	return codes, tx.Commit()
}

// DisableTwoFactor removes the authenticator app and the recovery codes of an account.
func (s *Store) DisableTwoFactor(ctx context.Context, userID uuid.UUID) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, table := range []string{"recovery_codes", "user_two_factor"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE user_id = ?`, userID.String()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func replaceRecoveryCodes(ctx context.Context, tx *sql.Tx, userID uuid.UUID) ([]string, error) {
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, userID.String()); err != nil {
		return nil, err
	}
	codes := make([]string, recoveryCodeCount)
	for i := range codes {
		code := strings.ToLower(rand.Text()[:recoveryCodeLength])
		if _, err := tx.ExecContext(ctx, `INSERT INTO recovery_codes (user_id, code_hash) VALUES (?, ?)`, userID.String(), HashToken(code)); err != nil {
			return nil, err
		}
		codes[i] = code[:5] + "-" + code[5:10] + "-" + code[10:]
	}
	return codes, nil
}

func normalizeRecoveryCode(code string) string {
	return strings.ToLower(totp.NormalizeCode(code))
}

// affected tells whether a statement changed a row.
func affected(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
