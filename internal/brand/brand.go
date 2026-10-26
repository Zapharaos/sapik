package brand

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

var (
	// ErrNotFound is returned for an unknown brand, or a brand without a logo.
	ErrNotFound = errors.New("brand not found")
	// ErrBuiltin is returned when trying to delete a built-in brand.
	ErrBuiltin = errors.New("built-in brands cannot be deleted")
)

// customPrefix starts the key of every brand added by users.
const customPrefix = "c-"

// minLogoSize filters out the blank placeholders some icon services return.
const minLogoSize = 250

// Brand is a merchant an expense can be tagged with, shown with its logo.
type Brand struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Domain is the website the logo of a built-in brand comes from.
	Domain string `json:"domain,omitempty"`
	// AltDomains are other websites tried for a sharper logo (a local site...).
	AltDomains []string `json:"-"`
	// Aliases are other spellings matched in expense titles.
	Aliases []string `json:"aliases"`
	// Custom is set on brands added by users, with an uploaded logo.
	Custom bool `json:"custom"`
	// CreatedBy is the ID of the account that added a custom brand (empty for older ones).
	CreatedBy string `json:"createdBy,omitempty"`

	contentType string
}

// Service lists brands, stores custom ones and serves logos.
type Service struct {
	db         *sql.DB
	client     *http.Client
	cacheDir   string
	uploadsDir string
	// sources are URL templates of icon services, "%s" being the domain.
	sources []string

	// mu guards locks and failed.
	mu sync.Mutex
	// locks makes concurrent requests for the same logo wait for a single fetch,
	// while different logos are fetched in parallel.
	locks map[string]*sync.Mutex
	// failed remembers domains without any icon, to avoid asking again too often.
	failed map[string]time.Time
	// fetching bounds the number of logos fetched at the same time.
	fetching chan struct{}
}

// maxConcurrentFetches bounds the logos fetched at once (each asks several services).
const maxConcurrentFetches = 8

// NewService builds the brand service from the "brands" configuration.
func NewService(db *sql.DB, uploadsDir string) (*Service, error) {
	cacheDir := viper.GetString("brands.cache_dir")
	if cacheDir == "" {
		cacheDir = "data/brands"
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, fmt.Errorf("create brand cache directory: %w", err)
	}
	sources := viper.GetStringSlice("brands.logo_sources")
	if len(sources) == 0 {
		sources = []string{"https://www.google.com/s2/favicons?domain=%s&sz=128", "https://icons.duckduckgo.com/ip3/%s.ico"}
	}
	timeout, err := time.ParseDuration(viper.GetString("brands.timeout"))
	if err != nil || timeout <= 0 {
		timeout = 8 * time.Second
	}
	return &Service{
		db:         db,
		client:     &http.Client{Timeout: timeout},
		cacheDir:   cacheDir,
		uploadsDir: uploadsDir,
		sources:    sources,
		locks:      map[string]*sync.Mutex{},
		failed:     map[string]time.Time{},
		fetching:   make(chan struct{}, maxConcurrentFetches),
	}, nil
}

// List returns the built-in brands and the custom ones, sorted by name.
func (s *Service) List(ctx context.Context) ([]Brand, error) {
	custom, err := s.custom(ctx, "")
	if err != nil {
		return nil, err
	}
	list := make([]Brand, 0, len(builtin)+len(custom))
	for _, b := range builtin {
		if b.Aliases == nil {
			b.Aliases = []string{}
		}
		list = append(list, b)
	}
	list = append(list, custom...)
	sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	return list, nil
}

// Get returns a brand by key.
func (s *Service) Get(ctx context.Context, key string) (Brand, error) {
	if strings.HasPrefix(key, customPrefix) {
		list, err := s.custom(ctx, strings.TrimPrefix(key, customPrefix))
		if err != nil {
			return Brand{}, err
		}
		if len(list) == 0 {
			return Brand{}, ErrNotFound
		}
		return list[0], nil
	}
	for _, b := range builtin {
		if b.Key == key {
			return b, nil
		}
	}
	return Brand{}, ErrNotFound
}

// custom lists the custom brands, or one of them when id is set.
func (s *Service) custom(ctx context.Context, id string) ([]Brand, error) {
	query := `SELECT id, name, aliases, content_type, created_by FROM brands`
	args := []any{}
	if id != "" {
		query += ` WHERE id = ?`
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Brand{}
	for rows.Next() {
		var b Brand
		var rawID, aliases string
		if err := rows.Scan(&rawID, &b.Name, &aliases, &b.contentType, &b.CreatedBy); err != nil {
			return nil, err
		}
		b.Key = customPrefix + rawID
		b.Custom = true
		if err := json.Unmarshal([]byte(aliases), &b.Aliases); err != nil || b.Aliases == nil {
			b.Aliases = []string{}
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

// Create adds a custom brand with its logo, on behalf of an account.
func (s *Service) Create(ctx context.Context, name string, aliases []string, logo io.Reader, createdBy string) (Brand, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Brand{}, errors.New("name is required")
	}
	clean := []string{}
	for _, a := range aliases {
		if a = strings.TrimSpace(a); a != "" {
			clean = append(clean, a)
		}
	}

	head := make([]byte, 512)
	n, _ := io.ReadFull(logo, head)
	contentType := http.DetectContentType(head[:n])
	if !strings.HasPrefix(contentType, "image/") {
		return Brand{}, errors.New("the logo must be an image")
	}

	id := uuid.New()
	path := s.customLogoPath(id.String())
	f, err := os.Create(path)
	if err != nil {
		return Brand{}, err
	}
	_, err = f.Write(head[:n])
	if err == nil {
		_, err = io.Copy(f, logo)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
		return Brand{}, err
	}

	encoded, _ := json.Marshal(clean)
	_, err = s.db.ExecContext(ctx, `INSERT INTO brands (id, name, aliases, content_type, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id.String(), name, string(encoded), contentType, createdBy, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		_ = os.Remove(path)
		return Brand{}, err
	}
	return Brand{Key: customPrefix + id.String(), Name: name, Aliases: clean, Custom: true, CreatedBy: createdBy, contentType: contentType}, nil
}

// Delete removes a custom brand; the expenses tagged with it lose their brand.
func (s *Service) Delete(ctx context.Context, key string) error {
	if !strings.HasPrefix(key, customPrefix) {
		if _, err := s.Get(ctx, key); err == nil {
			return ErrBuiltin
		}
		return ErrNotFound
	}
	id := strings.TrimPrefix(key, customPrefix)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `DELETE FROM brands WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `UPDATE expenses SET brand = '' WHERE brand = ?`, key); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := os.Remove(s.customLogoPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		zap.L().Warn("Failed to remove brand logo", zap.String("key", key), zap.Error(err))
	}
	return nil
}

func (s *Service) customLogoPath(id string) string {
	return filepath.Join(s.uploadsDir, "brand-"+id)
}

// Logo returns the path and content type of a brand logo. Built-in logos are
// fetched from the icon services on first use, then served from the cache.
func (s *Service) Logo(ctx context.Context, key string) (string, string, error) {
	b, err := s.Get(ctx, key)
	if err != nil {
		return "", "", err
	}
	if b.Custom {
		return s.customLogoPath(strings.TrimPrefix(key, customPrefix)), b.contentType, nil
	}

	path := filepath.Join(s.cacheDir, b.Key)
	if contentType, ok := cachedType(path); ok {
		return path, contentType, nil
	}

	lock := s.lockFor(b.Key)
	lock.Lock()
	defer lock.Unlock()
	if contentType, ok := cachedType(path); ok {
		return path, contentType, nil
	}
	s.mu.Lock()
	at, failed := s.failed[b.Key]
	s.mu.Unlock()
	if failed && time.Since(at) < 24*time.Hour {
		return "", "", ErrNotFound
	}

	select {
	case s.fetching <- struct{}{}:
	case <-ctx.Done():
		return "", "", ctx.Err()
	}
	data := s.fetch(ctx, append([]string{b.Domain}, b.AltDomains...))
	<-s.fetching
	if data == nil {
		s.mu.Lock()
		s.failed[b.Key] = time.Now()
		s.mu.Unlock()
		return "", "", ErrNotFound
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", "", err
	}
	return path, http.DetectContentType(data), nil
}

// lockFor returns the lock serializing the fetches of one logo.
func (s *Service) lockFor(key string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	lock, ok := s.locks[key]
	if !ok {
		lock = &sync.Mutex{}
		s.locks[key] = lock
	}
	return lock
}

// cachedType reports whether a logo is cached, with its content type.
func cachedType(path string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	if n == 0 {
		return "", false
	}
	return http.DetectContentType(head[:n]), true
}

// fetch asks every icon service for the domains, with and without "www.",
// and keeps the sharpest image: services often return a better icon for one of them.
func (s *Service) fetch(ctx context.Context, domains []string) []byte {
	hosts := []string{}
	for _, domain := range domains {
		hosts = append(hosts, domain)
		if !strings.HasPrefix(domain, "www.") {
			hosts = append(hosts, "www."+domain)
		}
	}

	// The services are asked in parallel so the first display of a logo stays quick.
	results := make(chan []byte)
	var wg sync.WaitGroup
	for _, source := range s.sources {
		for _, host := range hosts {
			wg.Add(1)
			go func(url, host string) {
				defer wg.Done()
				data, err := s.get(ctx, url)
				if err != nil {
					zap.L().Debug("Brand logo source failed", zap.String("domain", host), zap.Error(err))
				}
				results <- data
			}(fmt.Sprintf(source, host), host)
		}
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	var best []byte
	bestSide := 0
	for data := range results {
		side := iconSide(data)
		if side > bestSide || (side == bestSide && len(data) > len(best)) {
			best, bestSide = data, side
		}
	}
	return best
}

// iconSide returns the largest side, in pixels, of an icon (0 when unreadable).
// ICO files hold several sizes: the largest entry counts.
func iconSide(data []byte) int {
	if bytes.HasPrefix(data, []byte{0, 0, 1, 0}) && len(data) >= 6 {
		best := 0
		count := int(binary.LittleEndian.Uint16(data[4:6]))
		for i := 0; i < count && 6+16*(i+1) <= len(data); i++ {
			side := int(data[6+16*i])
			if side == 0 {
				side = 256
			}
			best = max(best, side)
		}
		return best
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0
	}
	return max(cfg.Width, cfg.Height)
}

func (s *Service) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "sapik-backend")
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if len(data) < minLogoSize || !strings.HasPrefix(http.DetectContentType(data), "image/") && !bytes.HasPrefix(data, []byte{0, 0, 1, 0}) {
		return nil, errors.New("no usable image")
	}
	return data, nil
}
