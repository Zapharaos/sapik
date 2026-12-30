package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/oauth2"
)

var (
	// ErrSSODisabled is returned when there is no provider to sign in with.
	ErrSSODisabled = errors.New("single sign-on is not enabled")
	// ErrIdentityTaken is returned when linking an identity that is another account's.
	ErrIdentityTaken = errors.New("this identity is linked to another account")
	// ErrNoPassword is returned when an account would be left without any way to sign in.
	ErrNoPassword = errors.New("choose a password first")
	// ErrIdentityEmail is returned when the provider gives no usable email for a new account.
	ErrIdentityEmail = errors.New("the provider gave no verified email")
)

// Provider is the OpenID Connect provider, ready for a sign-in
// (authorization code + PKCE).
type Provider struct {
	settings SSOSettings
	oidc     *oidc.Provider
	oauth    oauth2.Config
}

// Identity is who the provider says is signing in.
type Identity struct {
	Issuer  string
	Subject string
	Email   string
	// EmailRefused is set when the provider says the email is not verified. Many say nothing:
	// it is accepted then, as an email never gives access to an existing account.
	EmailRefused bool
	Name         string
	Groups       []string
}

// ssoClient bounds every request to the provider.
var ssoClient = &http.Client{Timeout: 10 * time.Second}

var (
	issuersMu sync.Mutex
	issuers   = map[string]*oidc.Provider{}
)

// discover reads the configuration of an issuer, once.
func discover(ctx context.Context, issuer string) (*oidc.Provider, error) {
	issuersMu.Lock()
	p := issuers[issuer]
	issuersMu.Unlock()
	if p != nil {
		return p, nil
	}
	// Outside the lock: a slow provider must not block the other sign-ins.
	p, err := oidc.NewProvider(oidc.ClientContext(ctx, ssoClient), issuer)
	if err != nil {
		return nil, err
	}
	issuersMu.Lock()
	issuers[issuer] = p
	issuersMu.Unlock()
	return p, nil
}

func forgetIssuer(issuer string) {
	issuersMu.Lock()
	delete(issuers, issuer)
	issuersMu.Unlock()
}

// Provider returns the provider to sign in with, answering at redirectURL.
func (s *Store) Provider(ctx context.Context, redirectURL string) (*Provider, error) {
	stored, err := s.storedSSO(ctx)
	if err != nil {
		return nil, err
	}
	if !stored.Enabled {
		return nil, ErrSSODisabled
	}
	secret := ""
	if len(stored.Secret) > 0 {
		if secret, err = s.Cipher.decrypt(stored.Secret, ssoSecretOwner); err != nil {
			return nil, err
		}
	}
	p, err := discover(ctx, stored.Issuer)
	if err != nil {
		return nil, err
	}
	return &Provider{settings: stored.SSOSettings, oidc: p, oauth: oauth2.Config{
		ClientID: stored.ClientID, ClientSecret: secret, Endpoint: p.Endpoint(), RedirectURL: redirectURL,
		Scopes: append([]string{oidc.ScopeOpenID, "profile", "email"}, stored.Scopes...),
	}}, nil
}

// AuthURL is the page of the provider to sign in at.
func (p *Provider) AuthURL(state, nonce, verifier string) string {
	return p.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce))
}

// Exchange trades the code sent back by the provider for a verified identity.
func (p *Provider) Exchange(ctx context.Context, code, verifier, nonce string) (Identity, error) {
	ctx = oidc.ClientContext(ctx, ssoClient)
	token, err := p.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("code exchange: %w", err)
	}
	raw, _ := token.Extra("id_token").(string)
	idToken, err := p.oidc.Verifier(&oidc.Config{ClientID: p.oauth.ClientID}).Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("verify id_token: %w", err)
	}
	if idToken.Nonce != nonce {
		return Identity{}, errors.New("nonce mismatch")
	}
	claims := map[string]any{}
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, err
	}
	// Some providers only give the email or the groups in the userinfo answer.
	if p.oidc.UserInfoEndpoint() != "" {
		if err := p.addUserInfo(ctx, token, idToken.Subject, claims); err != nil {
			usesGroups := len(p.settings.AllowedGroups) > 0 || len(p.settings.AdminGroups) > 0
			if usesGroups && claimGroups(claims, p.settings.GroupsClaim) == nil {
				// Unknown groups are not "no group": going on would remove an administrator.
				return Identity{}, fmt.Errorf("userinfo, needed for the groups: %w", err)
			}
			zap.L().Warn("SSO userinfo failed, using the ID token alone", zap.Error(err))
		}
	}

	text := func(key string) string { v, _ := claims[key].(string); return strings.TrimSpace(v) }
	id := Identity{
		Issuer: p.settings.Issuer, Subject: idToken.Subject, Email: strings.ToLower(text("email")),
		EmailRefused: fmt.Sprint(claims["email_verified"]) == "false",
		Groups:       claimGroups(claims, p.settings.GroupsClaim),
	}
	local, _, _ := strings.Cut(id.Email, "@")
	for _, name := range []string{text("name"), text("given_name"), text("preferred_username"), local} {
		if name != "" {
			id.Name = name
			break
		}
	}
	return id, nil
}

// addUserInfo fills the claims missing from the ID token.
func (p *Provider) addUserInfo(ctx context.Context, token *oauth2.Token, subject string, claims map[string]any) error {
	info, err := p.oidc.UserInfo(ctx, oauth2.StaticTokenSource(token))
	if err != nil {
		return err
	}
	if info.Subject != subject {
		return errors.New("userinfo is about someone else")
	}
	extra := map[string]any{}
	if err := info.Claims(&extra); err != nil {
		return err
	}
	for k, v := range extra {
		if _, ok := claims[k]; !ok {
			claims[k] = v
		}
	}
	return nil
}

// Allows tells whether an identity is in the groups that may sign in.
func (p *Provider) Allows(id Identity) bool {
	return len(p.settings.AllowedGroups) == 0 || overlap(id.Groups, p.settings.AllowedGroups)
}

// Admin tells whether an identity must be an administrator (managed is false
// when the provider does not decide).
func (p *Provider) Admin(id Identity) (admin, managed bool) {
	return overlap(id.Groups, p.settings.AdminGroups), len(p.settings.AdminGroups) > 0
}

func overlap(list, values []string) bool {
	return slices.ContainsFunc(values, func(v string) bool { return slices.Contains(list, v) })
}

// claimGroups reads the groups at a path of the claims ("groups", "realm_access.roles"):
// a list, or a comma-separated text. nil when there are none.
func claimGroups(claims map[string]any, path string) []string {
	if path == "" {
		path = "groups"
	}
	// A claim may have dots in its own name ("https://example.com/groups").
	value, ok := claims[path]
	if !ok {
		value = claims
		for _, key := range strings.Split(path, ".") {
			object, _ := value.(map[string]any)
			value = object[key]
		}
	}
	switch v := value.(type) {
	case []any:
		groups := []string{}
		for _, item := range v {
			if group, ok := item.(string); ok {
				groups = append(groups, group)
			}
		}
		return groups
	case string:
		return cleanList(strings.Split(v, ","))
	}
	return nil
}

// UserByIdentity returns the account linked to an identity.
func (s *Store) UserByIdentity(ctx context.Context, id Identity) (User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users
		WHERE id = (SELECT user_id FROM user_identities WHERE issuer = ? AND subject = ?)`, id.Issuer, id.Subject))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// SignupSSO creates an account, without a password, for an identity. An
// existing account is never taken over by its email: its owner links it.
func (s *Store) SignupSSO(ctx context.Context, id Identity) (User, error) {
	if _, err := s.UserByEmail(ctx, id.Email); err == nil {
		return User{}, ErrEmailTaken
	} else if !errors.Is(err, ErrNotFound) {
		return User{}, err
	}
	settings, err := s.SignupSettings(ctx)
	if err != nil {
		return User{}, err
	}
	if !settings.SSOSignup {
		return User{}, ErrSignupClosed
	}
	if id.EmailRefused || !ValidEmail(id.Email) {
		return User{}, ErrIdentityEmail
	}
	userID := uuid.New()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO users (id, email, name, password_hash, created_at) VALUES (?, ?, ?, '', ?)`,
		userID.String(), id.Email, id.Name, now); err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO user_identities (user_id, issuer, subject, created_at) VALUES (?, ?, ?, ?)`,
		userID.String(), id.Issuer, id.Subject, now); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return s.GetUser(ctx, userID)
}

// LinkIdentity lets an account sign in with an identity, instead of its previous one.
func (s *Store) LinkIdentity(ctx context.Context, userID uuid.UUID, id Identity) error {
	owner, err := s.UserByIdentity(ctx, id)
	if err == nil && owner.ID != userID {
		return ErrIdentityTaken
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO user_identities (user_id, issuer, subject, created_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET issuer = excluded.issuer, subject = excluded.subject, created_at = excluded.created_at`,
		userID.String(), id.Issuer, id.Subject, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

// UnlinkIdentity removes the identity of an account, which must have a password.
func (s *Store) UnlinkIdentity(ctx context.Context, u User) error {
	if !u.HasPassword {
		return ErrNoPassword
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM user_identities WHERE user_id = ?`, u.ID.String())
	return err
}
