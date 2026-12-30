package router

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/database"
	"github.com/Zapharaos/sapik-backend/internal/handlers"
	"github.com/Zapharaos/sapik-backend/internal/totp"
	"github.com/spf13/viper"
)

const testPassword = "correct horse"

type securityTest struct {
	t     *testing.T
	url   string
	h     *handlers.Handler
	store *auth.Store
	db    *sql.DB
	admin *client
}

// newSecurityTest starts the API with its administrator signed in.
func newSecurityTest(t *testing.T) *securityTest {
	dir := t.TempDir()
	viper.Set("storage.uploads", filepath.Join(dir, "uploads"))
	viper.Set("brands.cache_dir", filepath.Join(dir, "brands"))
	viper.Set("auth.encryption_key", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	db, err := database.Open(filepath.Join(dir, "sapik.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	h, err := handlers.NewHandler(db)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(h).Router)
	t.Cleanup(server.Close)
	viper.Set("auth.public_url", server.URL)
	s := &securityTest{t: t, url: server.URL, h: h, store: auth.NewStore(db, time.Hour), db: db, admin: newClient(t, server.URL)}
	first, err := s.store.CreateInvite(context.Background(), nil, "", true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	s.admin.expect(201, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: first.Token, Email: "admin@example.com", Name: "Admin", Password: testPassword}, nil)
	return s
}

// signup invites someone and returns their browser and account.
func (s *securityTest) signup(email string) (*client, auth.User) {
	s.t.Helper()
	var inv auth.Invite
	s.admin.expect(201, "POST", "/api/v1/admin/invites", nil, &inv)
	c := newClient(s.t, s.url)
	var me handlers.MeResponse
	c.expect(201, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: inv.Token, Email: email, Name: "Bea", Password: testPassword}, &me)
	return c, *me.User
}

func (c *client) me() *auth.User {
	c.t.Helper()
	var me handlers.MeResponse
	c.expect(200, "GET", "/api/v1/auth/me", nil, &me)
	return me.User
}

func login(email string) map[string]string {
	return map[string]string{"email": email, "password": testPassword}
}

func (s *securityTest) audited(event, search string, failed bool) {
	s.t.Helper()
	var list []auth.AuditEvent
	s.admin.expect(200, "GET", "/api/v1/admin/audit?event="+event+"&search="+url.QueryEscape(search), nil, &list)
	for _, e := range list {
		if e.Failed == failed && e.IP != "" {
			return
		}
	}
	s.t.Errorf("no audit event %q about %q (failed: %v): %+v", event, search, failed, list)
}

func TestTwoFactor(t *testing.T) {
	s := newSecurityTest(t)
	bea, user := s.signup("bea@example.com")

	bea.expect(401, "POST", "/api/v1/auth/2fa/setup", map[string]string{"password": "wrong"}, nil)
	var setup auth.TwoFactorSetup
	bea.expect(200, "POST", "/api/v1/auth/2fa/setup", map[string]string{"password": testPassword}, &setup)
	if !strings.HasPrefix(setup.QRCode, "data:image/png;base64,") {
		t.Fatal("no QR code")
	}
	code := func(at time.Time) map[string]string {
		c, err := totp.CodeAt(setup.Secret, at)
		if err != nil {
			t.Fatal(err)
		}
		return map[string]string{"code": c}
	}
	// Pending: signing in still only needs the password.
	var me handlers.MeResponse
	phone := newClient(t, s.url)
	phone.expect(200, "POST", "/api/v1/auth/login", login("bea@example.com"), &me)
	if me.User == nil {
		t.Fatal("a setup not confirmed must not ask for a code")
	}
	bea.expect(400, "POST", "/api/v1/auth/2fa/enable", map[string]string{"code": "000"}, nil)
	var recovery handlers.RecoveryCodesResponse
	now := time.Now()
	bea.expect(200, "POST", "/api/v1/auth/2fa/enable", code(now), &recovery)
	if u := bea.me(); !u.TwoFactor || u.RecoveryCodes != 10 || len(recovery.Codes) != 10 {
		t.Fatalf("not enabled: %+v", u)
	}
	bea.expect(409, "POST", "/api/v1/auth/2fa/setup", map[string]string{"password": testPassword}, nil)

	// The password alone opens nothing.
	stranger := newClient(t, s.url)
	me = handlers.MeResponse{}
	stranger.expect(200, "POST", "/api/v1/auth/login", login("bea@example.com"), &me)
	if me.User != nil || me.Challenge == "" || stranger.me() != nil {
		t.Fatalf("signed in without the code: %+v", me)
	}
	second := func(c map[string]string) map[string]string {
		return map[string]string{"challenge": me.Challenge, "code": c["code"]}
	}
	stranger.expect(400, "POST", "/api/v1/auth/login/2fa", second(code(now)), nil) // already used
	stranger.expect(401, "POST", "/api/v1/auth/login/2fa", map[string]string{"challenge": "other", "code": recovery.Codes[0]}, nil)
	stranger.expect(200, "POST", "/api/v1/auth/login/2fa", second(code(now.Add(totp.Period))), nil)
	if stranger.me() == nil {
		t.Fatal("not signed in after the code")
	}
	stranger.expect(401, "POST", "/api/v1/auth/login/2fa", second(map[string]string{"code": recovery.Codes[0]}), nil)

	// A recovery code works once, however it is typed.
	typed := map[string]string{"code": " " + strings.ToUpper(recovery.Codes[0])}
	stranger.expect(200, "POST", "/api/v1/auth/login", login("bea@example.com"), &me)
	stranger.expect(200, "POST", "/api/v1/auth/login/2fa", second(typed), nil)
	if u := stranger.me(); u.RecoveryCodes != 9 {
		t.Fatalf("recovery code not used up: %+v", u)
	}
	stranger.expect(200, "POST", "/api/v1/auth/login", login("bea@example.com"), &me)
	stranger.expect(400, "POST", "/api/v1/auth/login/2fa", second(typed), nil)
	s.audited("two-factor-code", "bea@", true)

	// A password link does not go around it.
	var reset auth.Reset
	s.admin.expect(201, "POST", "/api/v1/admin/users/"+user.ID.String()+"/reset", nil, &reset)
	other := newClient(t, s.url)
	me = handlers.MeResponse{}
	other.expect(200, "POST", "/api/v1/auth/reset", handlers.ResetInput{Token: reset.Token, Password: testPassword}, &me)
	if me.Challenge == "" || other.me() != nil {
		t.Fatal("signed in by a password link without the code")
	}

	// The administrator turns it off for someone who lost their device.
	bea.expect(200, "POST", "/api/v1/auth/login/2fa", second(map[string]string{"code": recovery.Codes[1]}), nil)
	bea.expect(403, "DELETE", "/api/v1/admin/users/"+user.ID.String()+"/2fa", nil, nil)
	s.admin.expect(204, "DELETE", "/api/v1/admin/users/"+user.ID.String()+"/2fa", nil, nil)
	if u := bea.me(); u.TwoFactor || u.RecoveryCodes != 0 {
		t.Fatalf("still enabled: %+v", u)
	}
	s.audited("two-factor-disabled", "bea@", false)
}

func TestTwoFactorAttemptsAreLimited(t *testing.T) {
	s := newSecurityTest(t)
	var setup auth.TwoFactorSetup
	s.admin.expect(200, "POST", "/api/v1/auth/2fa/setup", map[string]string{"password": testPassword}, &setup)
	for range 10 {
		s.admin.expect(400, "POST", "/api/v1/auth/2fa/enable", map[string]string{"code": "x"}, nil)
	}
	code, _ := totp.CodeAt(setup.Secret, time.Now())
	s.admin.expect(429, "POST", "/api/v1/auth/2fa/enable", map[string]string{"code": code}, nil)
}

func TestAccountAdministration(t *testing.T) {
	s := newSecurityTest(t)
	bea, user := s.signup("bea@example.com")
	path := "/api/v1/admin/users/" + user.ID.String()
	me := "/api/v1/admin/users/" + s.admin.me().ID.String()

	bea.expect(403, "PUT", path, map[string]bool{"admin": true}, nil)
	bea.expect(403, "GET", "/api/v1/admin/audit", nil, nil)
	bea.expect(403, "GET", "/api/v1/admin/settings", nil, nil)

	// An administrator always remains.
	s.admin.expect(409, "PUT", me, map[string]bool{"admin": false}, nil)
	s.admin.expect(409, "PUT", me, map[string]bool{"admin": true, "disabled": true}, nil)
	s.admin.expect(200, "PUT", path, map[string]bool{"admin": true}, nil)
	if !bea.me().Admin {
		t.Fatal("not an administrator")
	}

	// A disabled account is signed out and cannot come back.
	s.admin.expect(200, "PUT", path, map[string]bool{"disabled": true}, nil)
	if bea.me() != nil {
		t.Fatal("still signed in")
	}
	bea.expect(403, "POST", "/api/v1/auth/login", login("bea@example.com"), nil)
	// What is not sent does not change: a page out of date must not enable her again.
	var changed auth.User
	s.admin.expect(200, "PUT", path, map[string]bool{"admin": false}, &changed)
	if changed.Admin || !changed.Disabled {
		t.Fatalf("access: %+v", changed)
	}
	s.admin.expect(200, "PUT", path, map[string]bool{"disabled": false}, nil)
	bea.expect(200, "POST", "/api/v1/auth/login", login("bea@example.com"), nil)
	s.audited("admin-granted", "bea@", false)
	s.audited("account-disabled", "bea@", false)
	s.audited("login", "bea@", true)
	s.audited("login", "bea@", false)

	// Closed sign-ups refuse the invitations, even those already sent.
	var inv auth.Invite
	s.admin.expect(201, "POST", "/api/v1/admin/invites", nil, &inv)
	s.admin.expect(200, "PUT", "/api/v1/admin/settings/signup", auth.SignupSettings{}, nil)
	newcomer := newClient(t, s.url)
	in := auth.SignupInput{Token: inv.Token, Email: "caro@example.com", Name: "Caro", Password: testPassword}
	newcomer.expect(403, "GET", "/api/v1/auth/invites/"+inv.Token, nil, nil)
	newcomer.expect(403, "POST", "/api/v1/auth/signup", in, nil)
	s.admin.expect(200, "PUT", "/api/v1/admin/settings/signup", auth.SignupSettings{Signup: true}, nil)
	newcomer.expect(201, "POST", "/api/v1/auth/signup", in, nil)
}

func TestPruneAudit(t *testing.T) {
	s := newSecurityTest(t)
	ctx := context.Background()
	if err := s.store.PruneAudit(ctx, 365); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.store.ListAudit(ctx, auth.AuditFilter{}); len(list) == 0 || list[0].IP == "" {
		t.Fatalf("recent events must be kept whole: %+v", list)
	}
	// A month later, the address and the browser go, the events stay.
	if _, err := s.db.Exec(`UPDATE audit_events SET at = ?`, time.Now().UTC().AddDate(0, 0, -31).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	s.h.Tidy(ctx)
	if list, _ := s.store.ListAudit(ctx, auth.AuditFilter{}); len(list) == 0 || list[0].IP != "" || list[0].UserAgent != "" {
		t.Fatalf("addresses kept, or events lost: %+v", list)
	}
	if err := s.store.PruneAudit(ctx, -1); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.store.ListAudit(ctx, auth.AuditFilter{}); len(list) != 0 {
		t.Fatalf("old events kept: %+v", list)
	}
}

const clientSecret = "the-client-secret"

// fakeIDP is an OpenID Connect provider answering the claims of the test.
type fakeIDP struct {
	*httptest.Server
	key    *rsa.PrivateKey
	claims map[string]any
}

func newFakeIDP(t *testing.T) *fakeIDP {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	idp := &fakeIDP{Server: httptest.NewServer(mux), key: key}
	t.Cleanup(idp.Close)
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"issuer": idp.URL, "authorization_endpoint": idp.URL + "/auth", "token_endpoint": idp.URL + "/token",
			"jwks_uri": idp.URL + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"keys": []any{map[string]string{"kty": "RSA", "alg": "RS256", "use": "sig",
			"n": b64(key.N.Bytes()), "e": b64(big.NewInt(int64(key.E)).Bytes())}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if _, secret, _ := r.BasicAuth(); secret != clientSecret && r.FormValue("client_secret") != clientSecret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		payload, _ := json.Marshal(idp.claims)
		signed := b64([]byte(`{"alg":"RS256"}`)) + "." + b64(payload)
		sum := sha256.Sum256([]byte(signed))
		signature, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
		reply(w, map[string]any{"access_token": "a", "token_type": "Bearer", "id_token": signed + "." + b64(signature)})
	})
	return idp
}

func (idp *fakeIDP) settings() map[string]any {
	return map[string]any{"enabled": true, "name": "Company", "issuer": idp.URL, "clientId": "sapik", "clientSecret": clientSecret}
}

// location opens a page without following where it redirects.
func (c *client) location(target string) *url.URL {
	c.t.Helper()
	browser := *c.http
	browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := browser.Get(target)
	if err != nil {
		c.t.Fatal(err)
	}
	res.Body.Close()
	to, err := res.Location()
	if err != nil {
		c.t.Fatalf("%s: %d, no redirection", target, res.StatusCode)
	}
	return to
}

// answer makes the provider sign the person in, and returns the address it sends them back to.
func (idp *fakeIDP) answer(at *url.URL, claims map[string]any) string {
	q := at.Query()
	idp.claims = map[string]any{"iss": idp.URL, "aud": "sapik", "exp": time.Now().Add(time.Hour).Unix(), "nonce": q.Get("nonce")}
	maps.Copy(idp.claims, claims)
	return q.Get("redirect_uri") + "?code=c&state=" + url.QueryEscape(q.Get("state"))
}

func (idp *fakeIDP) login(c *client, claims map[string]any) string {
	c.t.Helper()
	return c.location(idp.answer(c.location(c.base+"/api/v1/auth/sso/login?next=/trips/1"), claims)).RequestURI()
}

func TestSSO(t *testing.T) {
	s := newSecurityTest(t)
	idp := newFakeIDP(t)
	bea, user := s.signup("bea@example.com")
	beaClaims := map[string]any{"sub": "bea", "email": "Bea@Example.com", "email_verified": true}

	if to := newClient(t, s.url).location(s.url + "/api/v1/auth/sso/login").RequestURI(); to != "/login?ssoError=failed" {
		t.Fatalf("no provider yet: %s", to)
	}
	s.admin.expect(400, "PUT", "/api/v1/admin/settings/sso", map[string]any{"enabled": true, "name": "x", "clientId": "x", "issuer": "http://example.com"}, nil)
	var settings map[string]any
	s.admin.expect(200, "PUT", "/api/v1/admin/settings/sso", idp.settings(), &settings)
	if out, _ := json.Marshal(settings); strings.Contains(string(out), clientSecret) || settings["clientSecretSet"] != true {
		t.Fatalf("settings: %s", out)
	}
	// The stored secret is kept for its server, and erased rather than handed over to another one.
	kept := idp.settings()
	kept["clientSecret"] = ""
	s.admin.expect(200, "PUT", "/api/v1/admin/settings/sso", kept, &settings)
	if settings["clientSecretSet"] != true {
		t.Fatal("secret lost")
	}
	elsewhere := newFakeIDP(t).settings()
	elsewhere["clientSecret"] = ""
	s.admin.expect(200, "PUT", "/api/v1/admin/settings/sso", elsewhere, &settings)
	if settings["clientSecretSet"] != false {
		t.Fatal("secret kept for another server")
	}
	s.admin.expect(200, "PUT", "/api/v1/admin/settings/sso", idp.settings(), nil)

	// By default nobody gets an account this way, and an email never opens an existing one.
	if to := idp.login(newClient(t, s.url), map[string]any{"sub": "caro", "email": "caro@example.com"}); to != "/login?ssoError=closed" {
		t.Fatalf("account created: %s", to)
	}
	s.audited("sso-login", "caro@", true)
	stranger := newClient(t, s.url)
	if to := idp.login(stranger, beaClaims); to != "/login?ssoError=exists" || stranger.me() != nil {
		t.Fatalf("existing account opened by its email: %s", to)
	}

	// Bea links her account; then signs in with it.
	bea.expect(401, "POST", "/api/v1/auth/sso/link", map[string]string{"password": "wrong"}, nil)
	link := func(c *client) *url.URL {
		var resp handlers.SSOLinkResponse
		c.expect(200, "POST", "/api/v1/auth/sso/link", map[string]string{"password": testPassword}, &resp)
		at, _ := url.Parse(resp.URL)
		return at
	}
	back := idp.answer(link(bea), beaClaims)
	if to := stranger.location(back).RequestURI(); to != "/login?ssoError=failed" {
		t.Fatalf("answer accepted from another browser: %s", to)
	}
	if to := bea.location(back).RequestURI(); to != "/account" || !bea.me().SSO {
		t.Fatalf("not linked: %s", to)
	}
	if to := bea.location(back).RequestURI(); to != "/login?ssoError=failed" {
		t.Fatalf("answer accepted twice: %s", to)
	}
	if to := idp.login(stranger, beaClaims); to != "/trips/1" || stranger.me() == nil || stranger.me().ID != user.ID {
		t.Fatalf("not signed in: %s", to)
	}
	if to := s.admin.location(idp.answer(link(s.admin), beaClaims)).RequestURI(); to != "/account?ssoError=taken" {
		t.Fatalf("identity linked twice: %s", to)
	}
	s.audited("sso-linked", "admin@", true)
	// A forged answer.
	at := stranger.location(s.url + "/api/v1/auth/sso/login")
	if to := stranger.location(idp.answer(at, map[string]any{"sub": "bea", "nonce": "other"})).RequestURI(); to != "/login?ssoError=failed" {
		t.Fatalf("wrong nonce accepted: %s", to)
	}

	// Disabled, she cannot come back this way either.
	path := "/api/v1/admin/users/" + user.ID.String()
	s.admin.expect(200, "PUT", path, map[string]bool{"disabled": true}, nil)
	if to := idp.login(stranger, beaClaims); to != "/login?ssoError=disabled" || stranger.me() != nil {
		t.Fatalf("disabled account signed in: %s", to)
	}
	s.audited("sso-login", "bea@", true)
	s.admin.expect(200, "PUT", path, map[string]bool{"disabled": false}, nil)
	bea.expect(200, "POST", "/api/v1/auth/login", login("bea@example.com"), nil)
	bea.expect(204, "DELETE", "/api/v1/auth/sso/link", nil, nil)
	s.audited("sso-linked", "bea@", false)
	s.audited("sso-login", "bea@", false)
}

func TestSSOLinkNeedsTheSecondFactor(t *testing.T) {
	s := newSecurityTest(t)
	s.admin.expect(200, "PUT", "/api/v1/admin/settings/sso", newFakeIDP(t).settings(), nil)
	var setup auth.TwoFactorSetup
	s.admin.expect(200, "POST", "/api/v1/auth/2fa/setup", map[string]string{"password": testPassword}, &setup)
	code, _ := totp.CodeAt(setup.Secret, time.Now())
	var recovery handlers.RecoveryCodesResponse
	s.admin.expect(200, "POST", "/api/v1/auth/2fa/enable", map[string]string{"code": code}, &recovery)

	s.admin.expect(400, "POST", "/api/v1/auth/sso/link", map[string]string{"password": testPassword}, nil)
	s.admin.expect(401, "POST", "/api/v1/auth/sso/link", map[string]string{"password": "wrong", "code": recovery.Codes[0]}, nil)
	s.admin.expect(200, "POST", "/api/v1/auth/sso/link", map[string]string{"password": testPassword, "code": recovery.Codes[0]}, nil)
}

func TestSSOProviderChange(t *testing.T) {
	s := newSecurityTest(t)
	bea, user := s.signup("bea@example.com")
	claims := map[string]any{"sub": "bea", "email": "bea@example.com"}
	for range 2 {
		idp := newFakeIDP(t)
		s.admin.expect(200, "PUT", "/api/v1/admin/settings/sso", idp.settings(), nil)
		if bea.me().SSO {
			t.Fatal("linked to a provider that is no longer used")
		}
		var resp handlers.SSOLinkResponse
		bea.expect(200, "POST", "/api/v1/auth/sso/link", map[string]string{"password": testPassword}, &resp)
		at, _ := url.Parse(resp.URL)
		if to := bea.location(idp.answer(at, claims)).RequestURI(); to != "/account" || !bea.me().SSO {
			t.Fatalf("not linked: %s", to)
		}
		phone := newClient(t, s.url)
		if to := idp.login(phone, claims); to != "/trips/1" || phone.me().ID != user.ID {
			t.Fatalf("not signed in: %s", to)
		}
	}
}

func TestSSOSignupAndGroups(t *testing.T) {
	s := newSecurityTest(t)
	idp := newFakeIDP(t)
	settings := idp.settings()
	settings["groupsClaim"] = "realm.roles"
	settings["allowedGroups"] = []string{"friends", "staff"}
	settings["adminGroups"] = []string{"staff"}
	s.admin.expect(200, "PUT", "/api/v1/admin/settings/sso", settings, nil)
	s.admin.expect(200, "PUT", "/api/v1/admin/settings/signup", auth.SignupSettings{SSOSignup: true}, nil)

	claims := func(sub string, groups ...string) map[string]any {
		return map[string]any{"sub": sub, "email": sub + "@example.com", "name": "Caro", "realm": map[string]any{"roles": groups}}
	}
	caro := newClient(t, s.url)
	if to := idp.login(caro, claims("caro", "others")); to != "/login?ssoError=denied" {
		t.Fatalf("group not checked: %s", to)
	}
	unverified := claims("caro", "friends")
	unverified["email_verified"] = false
	if to := idp.login(caro, unverified); to != "/login?ssoError=email" {
		t.Fatalf("unverified email accepted: %s", to)
	}
	if to := idp.login(caro, claims("caro", "staff")); to != "/trips/1" {
		t.Fatalf("no account created: %s", to)
	}
	if u := caro.me(); u == nil || !u.Admin || u.HasPassword || !u.SSO || u.Name != "Caro" {
		t.Fatalf("account: %+v", u)
	}
	// Her only way in cannot be removed, and she has no password to guess.
	caro.expect(409, "DELETE", "/api/v1/auth/sso/link", nil, nil)
	newClient(t, s.url).expect(401, "POST", "/api/v1/auth/login", map[string]string{"email": "caro@example.com"}, nil)

	if to := idp.login(caro, claims("caro", "friends")); to != "/trips/1" || caro.me().Admin {
		t.Fatalf("still an administrator out of the group: %s", to)
	}
	s.audited("admin-removed", "caro@", false)
}

func TestSSONextStaysInTheApp(t *testing.T) {
	s := newSecurityTest(t)
	idp := newFakeIDP(t)
	s.admin.expect(200, "PUT", "/api/v1/admin/settings/sso", idp.settings(), nil)
	s.admin.expect(200, "PUT", "/api/v1/admin/settings/signup", auth.SignupSettings{SSOSignup: true}, nil)
	c := newClient(t, s.url)
	for _, next := range []string{"https://evil.example", "//evil.example", `/\evil.example`, "evil"} {
		at := c.location(s.url + "/api/v1/auth/sso/login?next=" + url.QueryEscape(next))
		to := c.location(idp.answer(at, map[string]any{"sub": "caro", "email": "caro@example.com"}))
		if to.String() != s.url+"/" {
			t.Errorf("next %q leads to %s", next, to)
		}
	}
}
