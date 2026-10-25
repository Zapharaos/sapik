package rates

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// Source tells where an exchange rate comes from.
type Source string

const (
	// SourceIdentity is used when both currencies are the same.
	SourceIdentity Source = "identity"
	// SourceLive is a real-time rate fetched now.
	SourceLive Source = "live"
	// SourceHourly is a live rate fetched earlier and cached for that hour.
	SourceHourly Source = "hourly"
	// SourceDaily is a daily reference rate (ECB, or the fallback provider).
	SourceDaily Source = "daily"
	// SourceManual is a rate derived from amounts typed by the user.
	SourceManual Source = "manual"
)

// ErrUnavailable is returned when no provider can quote a pair at a date.
var ErrUnavailable = errors.New("exchange rate unavailable")

// Rate is the value of 1 Base expressed in Quote.
type Rate struct {
	Base   string  `json:"base"`
	Quote  string  `json:"quote"`
	Rate   float64 `json:"rate"`
	Source Source  `json:"source"`
	// Date is the day ("2006-01-02") or the hour ("2006-01-02T15", UTC) the rate applies to.
	Date string `json:"date"`
}

// Service resolves exchange rates and caches them in the database.
type Service struct {
	db          *sql.DB
	client      *http.Client
	liveURL     string
	dailyURL    string
	fallbackURL string
	liveWindow  time.Duration
	now         func() time.Time
}

// NewService builds a rate service from the "rates" configuration.
func NewService(db *sql.DB) *Service {
	timeout, err := time.ParseDuration(viper.GetString("rates.timeout"))
	if err != nil || timeout <= 0 {
		timeout = 8 * time.Second
	}
	liveWindow, err := time.ParseDuration(viper.GetString("rates.live_window"))
	if err != nil || liveWindow <= 0 {
		liveWindow = 3 * time.Hour
	}

	return &Service{
		db:          db,
		client:      &http.Client{Timeout: timeout},
		liveURL:     strings.TrimRight(viper.GetString("rates.live_url"), "/"),
		dailyURL:    strings.TrimRight(viper.GetString("rates.daily_url"), "/"),
		fallbackURL: strings.TrimRight(viper.GetString("rates.fallback_url"), "/"),
		liveWindow:  liveWindow,
		now:         time.Now,
	}
}

// Get returns the rate of base in quote at the given moment.
//
// Recent moments (within the live window, or in the future) use the live rate,
// cached per hour so that every expense of that hour shares it. Older moments
// reuse such an hourly rate when one was cached, and otherwise fall back to the
// daily reference rate of the expense's local day.
func (s *Service) Get(ctx context.Context, base, quote string, at time.Time) (Rate, error) {
	base, quote = strings.ToUpper(base), strings.ToUpper(quote)
	if base == quote {
		return Rate{Base: base, Quote: quote, Rate: 1, Source: SourceIdentity, Date: at.Format(time.DateOnly)}, nil
	}

	now := s.now()
	if now.Sub(at) < s.liveWindow {
		hour := now.UTC().Format("2006-01-02T15")
		if r, ok := s.cached(base, quote, hour); ok {
			r.Source = SourceLive
			return r, nil
		}
		r, err := s.fetchLive(ctx, base, quote)
		if err == nil {
			r.Date = hour
			s.store(r, hour)
			return r, nil
		}
		zap.L().Warn("Live rate unavailable, falling back to daily rate", zap.String("base", base), zap.String("quote", quote), zap.Error(err))
	} else if r, ok := s.cached(base, quote, at.UTC().Format("2006-01-02T15")); ok {
		r.Source = SourceHourly
		return r, nil
	}

	day := at.Format(time.DateOnly)
	if at.After(now) {
		day = now.Format(time.DateOnly)
	}
	if r, ok := s.cached(base, quote, day); ok {
		return r, nil
	}

	r, err := s.fetchDaily(ctx, base, quote, day)
	if err != nil {
		zap.L().Debug("Daily rate unavailable, trying fallback", zap.String("base", base), zap.String("quote", quote), zap.Error(err))
		r, err = s.fetchFallback(ctx, base, quote, day)
	}
	if err != nil {
		return Rate{}, fmt.Errorf("%w: %s/%s on %s: %v", ErrUnavailable, base, quote, day, err)
	}
	s.store(r, day)
	return r, nil
}

// cached reads a rate from the cache table.
func (s *Service) cached(base, quote, period string) (Rate, bool) {
	r := Rate{Base: base, Quote: quote}
	var source string
	err := s.db.QueryRow(`SELECT rate, source, rate_date FROM rates WHERE base = ? AND quote = ? AND period = ?`, base, quote, period).
		Scan(&r.Rate, &source, &r.Date)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			zap.L().Error("Read cached rate", zap.Error(err))
		}
		return Rate{}, false
	}
	r.Source = Source(source)
	return r, true
}

// store writes a rate in the cache table under the given period.
func (s *Service) store(r Rate, period string) {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO rates (base, quote, period, source, rate, rate_date, fetched_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		r.Base, r.Quote, period, string(r.Source), r.Rate, r.Date, s.now().UTC().Format(time.RFC3339))
	if err != nil {
		zap.L().Error("Store rate", zap.Error(err))
	}
}

// getJSON performs a GET request and decodes a JSON body.
func (s *Service) getJSON(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "sapik-backend")

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// fetchLive queries the real-time provider (Coinbase).
func (s *Service) fetchLive(ctx context.Context, base, quote string) (Rate, error) {
	var body struct {
		Data struct {
			Rates map[string]string `json:"rates"`
		} `json:"data"`
	}
	if err := s.getJSON(ctx, s.liveURL+"?currency="+base, &body); err != nil {
		return Rate{}, err
	}
	raw, ok := body.Data.Rates[quote]
	if !ok {
		return Rate{}, fmt.Errorf("live provider does not quote %s", quote)
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value <= 0 {
		return Rate{}, fmt.Errorf("invalid live rate %q", raw)
	}
	return Rate{Base: base, Quote: quote, Rate: value, Source: SourceLive}, nil
}

// fetchDaily queries the ECB reference rates (Frankfurter). On weekends and
// holidays the ECB publishes nothing, and the previous business day is returned.
func (s *Service) fetchDaily(ctx context.Context, base, quote, day string) (Rate, error) {
	var body struct {
		Date  string             `json:"date"`
		Rates map[string]float64 `json:"rates"`
	}
	url := fmt.Sprintf("%s/%s?from=%s&to=%s", s.dailyURL, day, base, quote)
	if err := s.getJSON(ctx, url, &body); err != nil {
		return Rate{}, err
	}
	value, ok := body.Rates[quote]
	if !ok || value <= 0 {
		return Rate{}, fmt.Errorf("daily provider does not quote %s", quote)
	}
	return Rate{Base: base, Quote: quote, Rate: value, Source: SourceDaily, Date: body.Date}, nil
}

// fetchFallback queries the community currency API, which covers far more
// currencies than the ECB (VND, IDR, ...) with one snapshot per day.
func (s *Service) fetchFallback(ctx context.Context, base, quote, day string) (Rate, error) {
	lowerBase, lowerQuote := strings.ToLower(base), strings.ToLower(quote)
	var body map[string]json.RawMessage
	url := fmt.Sprintf("%s@%s/v1/currencies/%s.json", s.fallbackURL, day, lowerBase)
	if err := s.getJSON(ctx, url, &body); err != nil {
		return Rate{}, err
	}

	var quotes map[string]float64
	if err := json.Unmarshal(body[lowerBase], &quotes); err != nil {
		return Rate{}, err
	}
	value, ok := quotes[lowerQuote]
	if !ok || value <= 0 {
		return Rate{}, fmt.Errorf("fallback provider does not quote %s", quote)
	}

	date := day
	if raw, ok := body["date"]; ok {
		_ = json.Unmarshal(raw, &date)
	}
	return Rate{Base: base, Quote: quote, Rate: value, Source: SourceDaily, Date: date}, nil
}
