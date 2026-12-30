package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5/middleware"
)

// A client can send any X-Forwarded-For: only what the trusted proxies appended counts.
func TestClientIP(t *testing.T) {
	for name, tc := range map[string]struct {
		resolve func(http.Handler) http.Handler
		xff     string
		want    string
	}{
		"no proxy":           {middleware.ClientIPFromRemoteAddr, "6.6.6.6", "192.0.2.1"},
		"two proxies":        {middleware.ClientIPFromXFFTrustedProxies(2), "203.0.113.7, 172.18.0.2", "203.0.113.7"},
		"spoofed":            {middleware.ClientIPFromXFFTrustedProxies(2), "6.6.6.6, 203.0.113.7, 172.18.0.2", "203.0.113.7"},
		"fewer than trusted": {middleware.ClientIPFromXFFTrustedProxies(2), "172.18.0.2", "192.0.2.1"},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil) // from 192.0.2.1
			r.Header.Set("X-Forwarded-For", tc.xff)
			tc.resolve(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				if got := clientIP(r); got != tc.want {
					t.Errorf("clientIP = %q, expected %q", got, tc.want)
				}
			})).ServeHTTP(httptest.NewRecorder(), r)
		})
	}
}
