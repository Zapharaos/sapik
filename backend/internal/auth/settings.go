package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

// SignupSettings says how accounts can be created.
type SignupSettings struct {
	// Signup lets people with an invitation sign up.
	Signup bool `json:"signup"`
	// SSOSignup creates an account at the first single sign-on of someone without one,
	// no invitation needed.
	SSOSignup bool `json:"ssoSignup"`
}

// SSOSettings describe the OpenID Connect provider, without its client secret.
type SSOSettings struct {
	Enabled bool   `json:"enabled"`
	Name    string `json:"name"`
	IconURL string `json:"iconUrl"`
	// Issuer is compared exactly by the discovery, trailing slash included.
	Issuer   string   `json:"issuer"`
	ClientID string   `json:"clientId"`
	Scopes   []string `json:"scopes"`
	// GroupsClaim is the path of the groups in the claims ("groups" by default).
	GroupsClaim string `json:"groupsClaim"`
	// AllowedGroups restricts the sign-in to these groups, when not empty.
	AllowedGroups []string `json:"allowedGroups"`
	// AdminGroups make (and otherwise unmake) administrators at each sign-in, when not empty.
	AdminGroups []string `json:"adminGroups"`
}

type storedSSO struct {
	SSOSettings
	Secret []byte `json:"secret,omitempty"` // encrypted
}

const (
	signupKey      = "signup"
	ssoKey         = "sso"
	ssoSecretOwner = "sso:client_secret"
)

// ErrSettingsInvalid wraps what is wrong in the settings.
var ErrSettingsInvalid = errors.New("invalid settings")

func (s *Store) getSetting(ctx context.Context, key string, out any) error {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), out)
}

func (s *Store) setSetting(ctx context.Context, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO app_settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, string(raw))
	return err
}

// SignupSettings returns how accounts can be created: by invitation only, unless changed.
func (s *Store) SignupSettings(ctx context.Context) (SignupSettings, error) {
	settings := SignupSettings{Signup: true}
	return settings, s.getSetting(ctx, signupKey, &settings)
}

// SetSignupSettings changes how accounts can be created.
func (s *Store) SetSignupSettings(ctx context.Context, settings SignupSettings) error {
	return s.setSetting(ctx, signupKey, settings)
}

func (s *Store) storedSSO(ctx context.Context) (storedSSO, error) {
	stored := storedSSO{SSOSettings: SSOSettings{Scopes: []string{}, AllowedGroups: []string{}, AdminGroups: []string{}}}
	return stored, s.getSetting(ctx, ssoKey, &stored)
}

// SSOSettings returns the provider, and whether a client secret is stored.
func (s *Store) SSOSettings(ctx context.Context) (SSOSettings, bool, error) {
	stored, err := s.storedSSO(ctx)
	return stored.SSOSettings, len(stored.Secret) > 0, err
}

// SetSSOSettings checks and stores the provider. An empty clientSecret keeps the stored one.
func (s *Store) SetSSOSettings(ctx context.Context, in SSOSettings, clientSecret string) error {
	for _, text := range []*string{&in.Name, &in.IconURL, &in.Issuer, &in.ClientID, &in.GroupsClaim} {
		*text = strings.TrimSpace(*text)
	}
	for _, list := range []*[]string{&in.Scopes, &in.AllowedGroups, &in.AdminGroups} {
		*list = cleanList(*list)
	}
	switch {
	case in.Enabled && (in.Name == "" || in.Issuer == "" || in.ClientID == ""):
		return invalid("the name, the issuer and the client ID are required")
	case in.Issuer != "" && !secureURL(in.Issuer):
		return invalid("the issuer must be an https address")
	case in.IconURL != "" && !secureURL(in.IconURL):
		return invalid("the icon must be an https address")
	}

	current, err := s.storedSSO(ctx)
	if err != nil {
		return err
	}
	next := storedSSO{SSOSettings: in, Secret: current.Secret}
	if clientSecret != "" {
		if next.Secret, err = s.Cipher.encrypt(clientSecret, ssoSecretOwner); err != nil {
			return err
		}
	} else if len(current.Secret) > 0 && current.Issuer != in.Issuer {
		// Pointed at another server, the stored secret would be handed over to it.
		return invalid("enter the client secret again: the issuer changed")
	}
	if in.Enabled {
		forgetIssuer(in.Issuer)
		if _, err := discover(ctx, in.Issuer); err != nil {
			return invalid("the provider does not answer: " + err.Error())
		}
	}
	return s.setSetting(ctx, ssoKey, next)
}

type settingsError string

func (e settingsError) Error() string        { return string(e) }
func (e settingsError) Is(target error) bool { return target == ErrSettingsInvalid }

func invalid(message string) error { return settingsError(message) }

// secureURL accepts https, and http on this machine only.
func secureURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}
	host := u.Hostname()
	return u.Scheme == "https" || u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1")
}

// cleanList trims the entries and drops the empty ones.
func cleanList(values []string) []string {
	out := []string{}
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
