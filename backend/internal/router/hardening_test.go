package router

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// The body of a request is bounded, before anyone signs in.
func TestBodyIsBounded(t *testing.T) {
	s := newSecurityTest(t)
	big := login("admin@example.com")
	big["password"] = strings.Repeat("x", 2<<20)
	newClient(t, s.url).expect(400, "POST", "/api/v1/auth/login", big, nil)
}

// Someone guessing a password from one address does not lock its owner out.
func TestGuessingDoesNotLockTheOwnerOut(t *testing.T) {
	viper.Set("server.trusted_proxies", 1)
	defer viper.Set("server.trusted_proxies", 0)
	s := newSecurityTest(t)
	c := newClient(t, s.url)
	wrong := map[string]string{"email": "admin@example.com", "password": "wrong"}
	for range 10 {
		c.expect(401, "POST", "/api/v1/auth/login", wrong, nil, "X-Forwarded-For", "203.0.113.1")
	}
	c.expect(429, "POST", "/api/v1/auth/login", wrong, nil, "X-Forwarded-For", "203.0.113.1")
	c.expect(200, "POST", "/api/v1/auth/login", login("admin@example.com"), nil, "X-Forwarded-For", "203.0.113.2")
}

func TestLogsHideTokens(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	defer zap.ReplaceGlobals(zap.New(core))()
	s := newSecurityTest(t)
	s.admin.expect(404, "GET", "/api/v1/auth/reset/"+auth.NewToken(), nil, nil)
	served := logs.FilterMessage("served").All()
	if path := served[len(served)-1].ContextMap()["path"]; path != "/api/v1/auth/reset/{token}" {
		t.Fatalf("logged %v", path)
	}
}

func TestErrorsAreJSON(t *testing.T) {
	s := newSecurityTest(t)
	res, err := http.Get(s.url + "/api/v1/auth/reset/nope")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); res.StatusCode != 404 || ct != "application/json" {
		t.Fatalf("%d %s", res.StatusCode, ct)
	}
}
