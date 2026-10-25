package rates

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/database"
)

// newTestService wires a service to a fake provider server and a fresh database.
func newTestService(t *testing.T, handler http.HandlerFunc) (*Service, *int32) {
	t.Helper()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)

	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	now := time.Date(2026, 10, 25, 14, 30, 0, 0, time.UTC)
	return &Service{
		db:          db,
		client:      srv.Client(),
		liveURL:     srv.URL + "/live",
		dailyURL:    srv.URL + "/daily",
		fallbackURL: srv.URL + "/fallback",
		liveWindow:  3 * time.Hour,
		now:         func() time.Time { return now },
	}, &calls
}

func providers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.HasPrefix(r.URL.Path, "/live"):
		_, _ = w.Write([]byte(`{"data":{"currency":"JPY","rates":{"EUR":"0.0061"}}}`))
	case strings.HasPrefix(r.URL.Path, "/daily/"):
		if r.URL.Query().Get("from") == "VND" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"amount":1,"base":"JPY","date":"2026-10-16","rates":{"EUR":0.0058}}`))
	case strings.HasPrefix(r.URL.Path, "/fallback@2026-10-18/v1/currencies/vnd.json"):
		_, _ = w.Write([]byte(`{"date":"2026-10-18","vnd":{"eur":0.000035}}`))
	default:
		http.NotFound(w, r)
	}
}

func TestRecentExpenseUsesLiveRateCachedPerHour(t *testing.T) {
	s, calls := newTestService(t, providers)
	at := time.Date(2026, 10, 25, 23, 0, 0, 0, time.FixedZone("JST", 9*3600)) // 14:00 UTC

	r, err := s.Get(context.Background(), "JPY", "EUR", at)
	if err != nil {
		t.Fatal(err)
	}
	if r.Source != SourceLive || r.Rate != 0.0061 || r.Date != "2026-10-25T14" {
		t.Fatalf("unexpected rate %+v", r)
	}

	if _, err := s.Get(context.Background(), "JPY", "EUR", at); err != nil {
		t.Fatal(err)
	}
	if *calls != 1 {
		t.Fatalf("the hourly cache should avoid a second call, got %d calls", *calls)
	}

	// Later, the same hour is served from the hourly cache.
	s.now = func() time.Time { return time.Date(2026, 10, 27, 9, 0, 0, 0, time.UTC) }
	r, err = s.Get(context.Background(), "JPY", "EUR", time.Date(2026, 10, 25, 14, 10, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if r.Source != SourceHourly || r.Rate != 0.0061 {
		t.Fatalf("expected the cached hourly rate, got %+v", r)
	}
}

func TestOldExpenseUsesDailyRate(t *testing.T) {
	s, _ := newTestService(t, providers)
	r, err := s.Get(context.Background(), "JPY", "EUR", time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if r.Source != SourceDaily || r.Rate != 0.0058 || r.Date != "2026-10-16" {
		t.Fatalf("unexpected rate %+v", r)
	}
}

func TestUnquotedCurrencyUsesFallback(t *testing.T) {
	s, _ := newTestService(t, providers)
	r, err := s.Get(context.Background(), "VND", "EUR", time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if r.Rate != 0.000035 || r.Date != "2026-10-18" {
		t.Fatalf("unexpected rate %+v", r)
	}
}

func TestSameCurrencyIsIdentity(t *testing.T) {
	s, calls := newTestService(t, providers)
	r, err := s.Get(context.Background(), "EUR", "eur", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if r.Rate != 1 || r.Source != SourceIdentity || *calls != 0 {
		t.Fatalf("unexpected rate %+v (%d calls)", r, *calls)
	}
}
