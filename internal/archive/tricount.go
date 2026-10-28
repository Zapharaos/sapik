package archive

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/Zapharaos/sapik-backend/internal/rates"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

// A shared Tricount is read the way the Tricount app opens a share link: an
// anonymous session, then the registry by its public key. This API is not
// documented by Tricount and may change.
const (
	tricountAPI       = "https://api.tricount.bunq.com"
	tricountUserAgent = "com.bunq.tricount.android:RELEASE:7.0.7:3174:ANDROID:13:C"
	tricountDateTime  = "2006-01-02 15:04:05.999999"
)

// ErrTricountNotFound is returned when no Tricount matches a link.
var ErrTricountNotFound = errors.New("no Tricount found for this link")

var tricountKey = regexp.MustCompile(`^[A-Za-z0-9]{6,64}$`)

// TricountKey extracts the public key of a Tricount from its share link
// (https://tricount.com/tAbCd..., with or without a language in the path), or
// accepts the key alone.
func TricountKey(link string) (string, error) {
	link = strings.TrimSpace(link)
	if tricountKey.MatchString(link) {
		return link, nil
	}
	u, err := url.Parse(link)
	if err != nil || u.Host == "" {
		return "", errors.New("paste the share link of the Tricount (https://tricount.com/...)")
	}
	host := strings.ToLower(u.Hostname())
	if host != "tricount.com" && !strings.HasSuffix(host, ".tricount.com") {
		return "", errors.New("the link must be a tricount.com link")
	}
	for _, k := range []string{"public_identifier_token", "token", "key"} {
		if v := u.Query().Get(k); tricountKey.MatchString(v) {
			return v, nil
		}
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	if last := segments[len(segments)-1]; tricountKey.MatchString(last) {
		return last, nil
	}
	return "", errors.New("no Tricount key in this link")
}

// Tricount reads shared Tricounts.
type Tricount struct {
	// BaseURL is the Tricount API (tricountAPI unless testing).
	BaseURL string
	Client  *http.Client
}

// NewTricount returns a reader of the Tricount API.
func NewTricount() *Tricount {
	return &Tricount{BaseURL: tricountAPI, Client: &http.Client{Timeout: 30 * time.Second}}
}

// Fetch reads the Tricount of a public key and describes it as an archive
// whose attachments point to their URLs.
func (tc *Tricount) Fetch(ctx context.Context, key string) (Archive, error) {
	headers := http.Header{}
	headers.Set("User-Agent", tricountUserAgent)
	installation := uuid.NewString()
	headers.Set("app-id", installation)
	headers.Set("X-Bunq-Client-Request-Id", uuid.NewString())

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return Archive{}, err
	}
	publicKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&privateKey.PublicKey)})
	body, _ := json.Marshal(map[string]string{
		"app_installation_uuid": installation,
		"client_public_key":     string(publicKey),
		"device_description":    "Android",
	})

	var session struct {
		Response []struct {
			Token *struct {
				Token string `json:"token"`
			} `json:"Token"`
			UserPerson *struct {
				ID int64 `json:"id"`
			} `json:"UserPerson"`
		} `json:"Response"`
	}
	if err := tc.call(ctx, http.MethodPost, "/v1/session-registry-installation", headers, body, &session); err != nil {
		return Archive{}, err
	}
	var token string
	var userID int64
	for _, item := range session.Response {
		if item.Token != nil {
			token = item.Token.Token
		}
		if item.UserPerson != nil {
			userID = item.UserPerson.ID
		}
	}
	if token == "" || userID == 0 {
		return Archive{}, errors.New("unexpected answer from Tricount")
	}
	headers.Set("X-Bunq-Client-Authentication", token)

	var registry struct {
		Response []struct {
			Registry *tricountRegistry `json:"Registry"`
		} `json:"Response"`
	}
	route := fmt.Sprintf("/v1/user/%d/registry?public_identifier_token=%s", userID, url.QueryEscape(key))
	if err := tc.call(ctx, http.MethodGet, route, headers, nil, &registry); err != nil {
		return Archive{}, err
	}
	if len(registry.Response) == 0 || registry.Response[0].Registry == nil {
		return Archive{}, ErrTricountNotFound
	}
	return registry.Response[0].Registry.archive()
}

func (tc *Tricount) call(ctx context.Context, method, route string, headers http.Header, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, tc.BaseURL+route, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header = headers.Clone()
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := tc.Client.Do(req)
	if err != nil {
		return fmt.Errorf("Tricount unreachable: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return ErrTricountNotFound
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("Tricount answered %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 100<<20)).Decode(out)
}

// The parts of a Tricount registry that are imported.
type tricountRegistry struct {
	Currency    string               `json:"currency"`
	Emoji       *string              `json:"emoji"`
	Title       string               `json:"title"`
	Description *string              `json:"description"`
	Memberships []tricountMembership `json:"memberships"`
	Entries     []struct {
		Entry tricountEntry `json:"RegistryEntry"`
	} `json:"all_registry_entry"`
}

// tricountMembership wraps a member under its kind (RegistryMembershipNonUser...).
type tricountMembership map[string]struct {
	ID    int64 `json:"id"`
	Alias struct {
		DisplayName string `json:"display_name"`
	} `json:"alias"`
}

func (m tricountMembership) member() (ref, name string) {
	for _, v := range m {
		return strconv.FormatInt(v.ID, 10), strings.TrimSpace(v.Alias.DisplayName)
	}
	return "", ""
}

type tricountAmount struct {
	Currency string `json:"currency"`
	Value    string `json:"value"`
}

// abs is the amount as a positive number (Tricount stores expenses negative).
func (a *tricountAmount) abs() float64 {
	if a == nil {
		return 0
	}
	v, _ := strconv.ParseFloat(a.Value, 64)
	return math.Abs(v)
}

type tricountEntry struct {
	Status          string             `json:"status"`
	Amount          tricountAmount     `json:"amount"`
	AmountLocal     *tricountAmount    `json:"amount_local"`
	Description     string             `json:"description"`
	TypeTransaction string             `json:"type_transaction"`
	MembershipOwned tricountMembership `json:"membership_owned"`
	Allocations     []struct {
		Amount      tricountAmount     `json:"amount"`
		AmountLocal *tricountAmount    `json:"amount_local"`
		Membership  tricountMembership `json:"membership"`
		Type        string             `json:"type"`
		ShareRatio  *float64           `json:"share_ratio"`
	} `json:"allocations"`
	Attachments []struct {
		URLs []struct {
			URL string `json:"url"`
		} `json:"urls"`
	} `json:"attachment"`
	Category       string  `json:"category"`
	CategoryCustom *string `json:"category_custom"`
	Date           string  `json:"date"`
}

// tricountCategories maps Tricount's categories to the default ones, by the
// words of their code (FOOD_AND_DRINK...); the first match wins.
var tricountCategories = []struct{ words, category string }{
	{"RESTAURANT FOOD DINING MEAL", "Restaurant"},
	{"GROCER SUPERMARKET", "Courses"},
	{"TRANSPORT TRAVEL CAR FUEL TAXI FLIGHT TRAIN PARKING", "Transport"},
	{"ACCOMMODATION LODGING HOTEL RENT", "Hébergement"},
	{"SIGHTSEE TOURIS MUSEUM", "Tourisme"},
	{"ENTERTAINMENT LEISURE ACTIVIT SPORT CULTURE", "Activités"},
	{"BAR NIGHTLIFE DRINK PARTY", "Bar & sorties"},
	{"GIFT", "Cadeaux"},
	{"SOUVENIR", "Souvenirs"},
	{"SHOPPING CLOTH", "Shopping"},
}

func tricountCategory(code string) string {
	code = strings.ToUpper(code)
	if code == "" || code == "UNCATEGORIZED" {
		return ""
	}
	for _, c := range tricountCategories {
		for _, w := range strings.Fields(c.words) {
			if strings.Contains(code, w) {
				return c.category
			}
		}
	}
	return "Autre"
}

func (r *tricountRegistry) archive() (Archive, error) {
	currency := money.Normalize(r.Currency)
	if !money.Valid(currency) {
		return Archive{}, fmt.Errorf("unknown Tricount currency %q", r.Currency)
	}
	a := Archive{App: "sapik", Version: Version, ExportedAt: time.Now().UTC(), Trip: Trip{
		Name: strings.TrimSpace(r.Title), Currency: currency, Participants: []Participant{}, Categories: []Category{},
	}, Expenses: []Expense{}}
	if a.Trip.Name == "" {
		a.Trip.Name = "Tricount"
	}
	if r.Emoji != nil {
		a.Trip.Emoji = *r.Emoji
	}
	if r.Description != nil {
		a.Trip.Description = strings.TrimSpace(*r.Description)
	}

	members := map[string]bool{}
	addMember := func(m tricountMembership) string {
		ref, name := m.member()
		if ref != "" && !members[ref] {
			members[ref] = true
			if name == "" {
				name = "?"
			}
			a.Trip.Participants = append(a.Trip.Participants, Participant{Ref: ref, Name: name})
		}
		return ref
	}
	for _, m := range r.Memberships {
		addMember(m)
	}

	for _, c := range trip.DefaultCategories() {
		a.Trip.Categories = append(a.Trip.Categories, Category{Ref: "default:" + c.Name, Name: c.Name, Icon: c.Icon, Color: c.Color})
	}
	custom := map[string]bool{}
	defaults := map[string]string{}
	for _, c := range trip.DefaultCategories() {
		defaults[strings.ToLower(c.Name)] = "default:" + c.Name
	}
	categoryOf := func(e tricountEntry) []string {
		if e.CategoryCustom != nil && strings.TrimSpace(*e.CategoryCustom) != "" {
			name := strings.TrimSpace(*e.CategoryCustom)
			// A custom category named like a default one is that one.
			if ref, ok := defaults[strings.ToLower(name)]; ok {
				return []string{ref}
			}
			ref := "custom:" + strings.ToLower(name)
			if !custom[ref] {
				custom[ref] = true
				a.Trip.Categories = append(a.Trip.Categories, Category{Ref: ref, Name: name, Icon: "🏷️", Color: "#64748b"})
			}
			return []string{ref}
		}
		if name := tricountCategory(e.Category); name != "" {
			return []string{"default:" + name}
		}
		return []string{}
	}

	foreign := map[string]int{}
	var first, last string
	for _, item := range r.Entries {
		e := item.Entry
		if e.Status != "" && e.Status != "ACTIVE" {
			continue
		}
		local := e.AmountLocal
		if local == nil || local.Currency == "" {
			local = &e.Amount
		}
		x := Expense{
			Title: strings.TrimSpace(e.Description), Currency: money.Normalize(local.Currency), Amount: local.abs(),
			Date: tricountDate(e.Date), PaidBy: addMember(e.MembershipOwned), Shares: []Share{},
			Categories: categoryOf(e), Attachments: []Attachment{},
		}
		if x.Title == "" {
			x.Title = "Tricount"
		}
		if x.Currency != currency {
			foreign[x.Currency]++
			x.AltCurrency, x.AltAmount, x.RateSource = currency, e.Amount.abs(), rates.SourceManual
			if x.Amount > 0 {
				x.Rate = x.AltAmount / x.Amount
			}
		}
		if day := x.Date; len(day) >= 10 {
			x.RateDate = day[:10]
			if first == "" || day[:10] < first {
				first = day[:10]
			}
			if day[:10] > last {
				last = day[:10]
			}
		}
		for i, att := range e.Attachments {
			if len(att.URLs) > 0 && att.URLs[0].URL != "" {
				x.Attachments = append(x.Attachments, Attachment{File: att.URLs[0].URL, Filename: attachmentName(att.URLs[0].URL, i)})
			}
		}

		// Who owes what, in the currency paid.
		type part struct {
			ref    string
			amount float64
			ratio  *float64
		}
		parts := []part{}
		ratios := true
		for _, al := range e.Allocations {
			amount := al.AmountLocal.abs()
			if al.AmountLocal == nil {
				amount = al.Amount.abs()
			}
			if amount == 0 && (al.ShareRatio == nil || *al.ShareRatio == 0) {
				continue
			}
			if al.Type != "RATIO" || al.ShareRatio == nil {
				ratios = false
			}
			parts = append(parts, part{addMember(al.Membership), amount, al.ShareRatio})
		}

		switch e.TypeTransaction {
		case "BALANCE", "INCOME":
			// A reimbursement is a transfer to each one paid back. An income
			// received by one is what they owe the others: a transfer from
			// each of them to the one who received it.
			for _, p := range parts {
				if p.ref == x.PaidBy || p.amount == 0 {
					continue
				}
				t := x
				t.Type, t.SplitMode, t.Amount = expense.TypeTransfer, expense.SplitEqual, p.amount
				t.Shares = []Share{{Participant: p.ref, Value: 1}}
				if e.TypeTransaction == "INCOME" {
					t.PaidBy, t.Shares[0].Participant = p.ref, x.PaidBy
				}
				if t.AltCurrency != "" {
					t.AltAmount = money.Round(p.amount*t.Rate, t.AltCurrency)
				}
				t.Categories = []string{}
				// The files go with the first transfer only.
				x.Attachments = []Attachment{}
				a.Expenses = append(a.Expenses, t)
			}
			continue
		}

		x.Type = expense.TypeExpense
		sum := 0.0
		for _, p := range parts {
			sum += p.amount
		}
		equal := ratios
		for _, p := range parts {
			if ratios && *p.ratio != *parts[0].ratio {
				equal = false
			}
		}
		switch {
		case equal:
			x.SplitMode = expense.SplitEqual
		case ratios:
			x.SplitMode = expense.SplitShares
		case math.Abs(sum-x.Amount) < money.Unit(x.Currency)/2:
			x.SplitMode = expense.SplitAmounts
		default:
			// Rounded parts that no longer add up: kept as proportions.
			x.SplitMode = expense.SplitShares
		}
		for _, p := range parts {
			value := p.amount
			switch {
			case equal:
				value = 1
			case ratios:
				value = *p.ratio
			}
			x.Shares = append(x.Shares, Share{Participant: p.ref, Value: value})
		}
		a.Expenses = append(a.Expenses, x)
	}

	// The second currency of the trip is the one most paid in, besides its own.
	best := 0
	for c, n := range foreign {
		if n > best || (n == best && c < a.Trip.AltCurrency) {
			a.Trip.AltCurrency, best = c, n
		}
	}
	a.Trip.StartDate, a.Trip.EndDate = first, last
	sort.SliceStable(a.Expenses, func(i, j int) bool { return a.Expenses[i].Date < a.Expenses[j].Date })
	return a, nil
}

// tricountDate turns a Tricount date (UTC) into the local time of the server.
func tricountDate(value string) string {
	t, err := time.ParseInLocation(tricountDateTime, value, time.UTC)
	if err != nil {
		return time.Now().Format(time.RFC3339)
	}
	return t.In(time.Local).Format(time.RFC3339)
}

func attachmentName(raw string, i int) string {
	if u, err := url.Parse(raw); err == nil {
		if name := path.Base(u.Path); strings.Contains(name, ".") && len(name) <= 120 {
			return name
		}
	}
	return fmt.Sprintf("tricount-%d", i+1)
}

// Download opens an attachment of a Tricount, at most max bytes. Only public
// https addresses are fetched: the URLs come from a registry anyone can edit.
func Download(ctx context.Context, raw string, max int64) (io.ReadCloser, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return nil, errors.New("not an https address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := downloader.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("answered %d", res.StatusCode)
	}
	if res.ContentLength > max {
		res.Body.Close()
		return nil, fmt.Errorf("larger than %d MB", max>>20)
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(res.Body, max), res.Body}, nil
}

// ExtensionFor returns a file extension for a content type ("" when unknown).
func ExtensionFor(contentType string) string {
	if exts, _ := mime.ExtensionsByType(contentType); len(exts) > 0 {
		return exts[0]
	}
	return ""
}

// downloader refuses to connect to private, loopback or link-local addresses.
var downloader = &http.Client{
	Timeout: 60 * time.Second,
	Transport: &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout: 10 * time.Second,
			Control: func(_, address string, _ syscall.RawConn) error {
				host, _, err := net.SplitHostPort(address)
				if err != nil {
					return err
				}
				ip := net.ParseIP(host)
				if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() ||
					ip.IsMulticast() || ip.IsLinkLocalMulticast() || isShared(ip) {
					return errors.New("address not allowed")
				}
				return nil
			},
		}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
	},
}

// isShared reports carrier-grade NAT addresses (100.64.0.0/10, e.g. Tailscale).
func isShared(ip net.IP) bool {
	ip4 := ip.To4()
	return ip4 != nil && ip4[0] == 100 && ip4[1]&0xC0 == 64
}
