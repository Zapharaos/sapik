package brand

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/database"
)

// pngOfSize returns a PNG whose encoded size grows with the side.
func pngOfSize(t *testing.T, side int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for x := 0; x < side; x++ {
		for y := 0; y < side; y++ {
			img.Set(x, y, color.RGBA{uint8(x * 7), uint8(y * 13), uint8(x * y), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newTestService(t *testing.T, handler http.HandlerFunc) (*Service, *int32) {
	t.Helper()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return &Service{
		db:         db,
		client:     srv.Client(),
		cacheDir:   t.TempDir(),
		uploadsDir: t.TempDir(),
		sources:    []string{srv.URL + "/a?d=%s", srv.URL + "/b?d=%s"},
		locks:      map[string]*sync.Mutex{},
		failed:     map[string]time.Time{},
		fetching:   make(chan struct{}, maxConcurrentFetches),
	}, &calls
}

func TestLogoKeepsTheLargestIconAndCachesIt(t *testing.T) {
	small, large := pngOfSize(t, 16), pngOfSize(t, 64)
	s, calls := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/a") && r.URL.Query().Get("d") == "airbnb.com":
			_, _ = w.Write(small)
		case strings.HasPrefix(r.URL.Path, "/b") && r.URL.Query().Get("d") == "www.airbnb.com":
			_, _ = w.Write(large)
		default:
			http.NotFound(w, r)
		}
	})

	path, contentType, err := s.Logo(context.Background(), "airbnb")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !bytes.Equal(data, large) || contentType != "image/png" {
		t.Fatalf("expected the largest icon as PNG, got %d bytes of %s", len(data), contentType)
	}

	before := atomic.LoadInt32(calls)
	if _, _, err := s.Logo(context.Background(), "airbnb"); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(calls) != before {
		t.Fatal("a cached logo must not be fetched again")
	}
}

func TestLogoWithoutAnyIcon(t *testing.T) {
	s, calls := newTestService(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })

	if _, _, err := s.Logo(context.Background(), "airbnb"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	before := atomic.LoadInt32(calls)
	if _, _, err := s.Logo(context.Background(), "airbnb"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if atomic.LoadInt32(calls) != before {
		t.Fatal("a domain without icon must not be asked again right away")
	}
	if _, _, err := s.Logo(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for an unknown brand, got %v", err)
	}
}

func TestCustomBrandLifecycle(t *testing.T) {
	ctx := context.Background()
	s, _ := newTestService(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })

	if _, err := s.Create(ctx, "Chez Mama", nil, strings.NewReader("not an image"), ""); err == nil {
		t.Fatal("expected an error for a logo that is not an image")
	}

	logo := pngOfSize(t, 32)
	b, err := s.Create(ctx, " Chez Mama ", []string{" mama ", "", "chez mama bkk"}, bytes.NewReader(logo), "")
	if err != nil {
		t.Fatal(err)
	}
	if b.Name != "Chez Mama" || len(b.Aliases) != 2 || !b.Custom || !strings.HasPrefix(b.Key, customPrefix) {
		t.Fatalf("unexpected brand %+v", b)
	}

	list, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range list {
		found = found || x.Key == b.Key
	}
	if !found || len(list) != len(builtin)+1 {
		t.Fatalf("custom brand missing from the list (%d brands)", len(list))
	}

	path, contentType, err := s.Logo(ctx, b.Key)
	if err != nil || contentType != "image/png" {
		t.Fatalf("custom logo: %v (%s)", err, contentType)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, logo) {
		t.Fatal("custom logo content changed")
	}

	// An expense tagged with the brand loses it when the brand is deleted.
	_, err = s.db.Exec(`INSERT INTO trips (id, name, currency, created_at, updated_at) VALUES ('t', 'T', 'EUR', '', '');
		INSERT INTO participants (id, trip_id, name, created_at) VALUES ('p', 't', 'P', '');
		INSERT INTO expenses (id, trip_id, title, date, paid_by, currency, amount, base_amount, created_at, updated_at, brand)
		VALUES ('e', 't', 'Dinner', '2026-10-20', 'p', 'EUR', 10, 10, '', '', ?)`, b.Key)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, b.Key); err != nil {
		t.Fatal(err)
	}
	var brandKey string
	if err := s.db.QueryRow(`SELECT brand FROM expenses WHERE id = 'e'`).Scan(&brandKey); err != nil || brandKey != "" {
		t.Fatalf("expense still tagged with %q (%v)", brandKey, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("custom logo file should be removed")
	}

	if err := s.Delete(ctx, "airbnb"); !errors.Is(err, ErrBuiltin) {
		t.Fatalf("expected ErrBuiltin, got %v", err)
	}
}

func TestIconSide(t *testing.T) {
	if side := iconSide(pngOfSize(t, 48)); side != 48 {
		t.Fatalf("png side = %d, want 48", side)
	}
	// ICO header with two entries: 16px and 0 (meaning 256px).
	ico := []byte{0, 0, 1, 0, 2, 0, 16, 16, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	if side := iconSide(ico); side != 256 {
		t.Fatalf("ico side = %d, want 256", side)
	}
	if side := iconSide([]byte("nope")); side != 0 {
		t.Fatalf("unreadable side = %d, want 0", side)
	}
}

func TestBuiltinKeysAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, b := range builtin {
		if seen[b.Key] || strings.HasPrefix(b.Key, customPrefix) || b.Domain == "" {
			t.Fatalf("invalid built-in brand %+v", b)
		}
		seen[b.Key] = true
	}
}
