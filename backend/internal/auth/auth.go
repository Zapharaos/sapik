// Package auth handles accounts, invitations and browser sessions.
//
// Sign-up is by invitation, or by a first single sign-on when an administrator
// allows it (OpenID Connect). A second factor (authenticator app) can protect
// the password. A session is either signed in to an account,
// or opened by participant links only (people taking part in a trip without
// an account). Secrets (session cookies, invitation and link tokens) are
// random and only their SHA-256 hash is stored.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var (
	// ErrNotFound is returned when a user, invitation or session does not exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalidCredentials is returned when an email and password do not match.
	ErrInvalidCredentials = errors.New("invalid email or password")
	// ErrEmailTaken is returned when signing up with an email already in use.
	ErrEmailTaken = errors.New("email already in use")
	// ErrInviteInvalid is returned for an unknown, expired or used invitation.
	ErrInviteInvalid = errors.New("invitation is invalid, expired or already used")
	// ErrSignupClosed is returned when an administrator closed the sign-ups.
	ErrSignupClosed = errors.New("sign-ups are closed")
	// ErrLastAdmin is returned when a change would leave no administrator.
	ErrLastAdmin = errors.New("there must be at least one administrator")
)

// User is an account.
type User struct {
	ID    uuid.UUID `json:"id"`
	Email string    `json:"email"`
	Name  string    `json:"name"`
	Admin bool      `json:"admin"`
	// Disabled accounts cannot sign in.
	Disabled bool `json:"disabled"`
	// HasPassword is false for an account that only signs in with SSO.
	HasPassword bool `json:"hasPassword"`
	TwoFactor   bool `json:"twoFactor"`
	// RecoveryCodes is how many are left.
	RecoveryCodes int `json:"recoveryCodes"`
	// SSO is set when the account is linked to an identity of the current provider.
	SSO       bool      `json:"sso"`
	CreatedAt time.Time `json:"createdAt"`
}

// Invite is an invitation to sign up.
type Invite struct {
	ID        uuid.UUID `json:"id"`
	Note      string    `json:"note"`
	Admin     bool      `json:"admin"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	// UsedAt is set once someone signed up with it (RFC 3339), empty before.
	UsedAt string `json:"usedAt"`
	// UsedBy is the name of who signed up with it.
	UsedBy string `json:"usedBy"`
	// Token is only known when the invitation is created.
	Token string `json:"token,omitempty"`
}

// Valid tells whether an invitation can still be used.
func (i Invite) Valid(now time.Time) bool {
	return i.UsedAt == "" && now.Before(i.ExpiresAt)
}

// Session is a browser session.
type Session struct {
	hash      string
	ExpiresAt time.Time
	// Renewed is set when the expiry was just pushed back, so the cookie should be sent again.
	Renewed bool
	// User is the signed-in account, nil for a session opened by links only.
	User *User
	// Participants are the participants this session opened the links of.
	Participants []uuid.UUID
}

// SignupInput creates an account from an invitation.
type SignupInput struct {
	Token    string `json:"token"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

// Normalize trims the input.
func (in *SignupInput) Normalize() {
	in.Token = strings.TrimSpace(in.Token)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Name = strings.TrimSpace(in.Name)
}

// Validate checks an input.
func (in *SignupInput) Validate() error {
	if in.Name == "" {
		return errors.New("name is required")
	}
	if !ValidEmail(in.Email) {
		return errors.New("email is invalid")
	}
	return ValidatePassword(in.Password)
}

// ValidEmail is a loose check: something@something.something.
func ValidEmail(email string) bool {
	at := strings.LastIndex(email, "@")
	return at > 0 && strings.Contains(email[at+1:], ".") && !strings.ContainsAny(email, " \t\n") && len(email) <= 254
}

// MinPasswordLength is the minimum number of characters of a password.
const MinPasswordLength = 8

// ValidatePassword checks the length of a password (bcrypt reads 72 bytes at most).
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return errors.New("password must have at least 8 characters")
	}
	if len(password) > 72 {
		return errors.New("password must have at most 72 bytes")
	}
	return nil
}

// HashPassword hashes a password with bcrypt.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	return string(hash), err
}

// dummyHash is compared against when an email is unknown, so that answering
// takes as long as for a wrong password.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("sapik-dummy-password"), 12)

// checkPassword compares a password with a hash ("" compares with the dummy hash and fails).
func checkPassword(hash, password string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// NewToken returns a random secret (256 bits, URL-safe).
func NewToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashToken returns the hash under which a secret is stored.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
