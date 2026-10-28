package router

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/database"
	"github.com/Zapharaos/sapik-backend/internal/handlers"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
	"github.com/spf13/viper"
)

// client is a browser with its own cookies.
type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T, base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: base, http: &http.Client{Jar: jar}}
}

// do sends a JSON request and decodes the answer into out (when not nil), returning the status.
func (c *client) do(method, path string, body any, out any, headers ...string) int {
	c.t.Helper()
	// A reader is sent as it is (with its Content-Type in headers), anything else as JSON.
	reader, raw := body.(io.Reader)
	if !raw && body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, c.base+path, reader)
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil && res.StatusCode < 300 {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			c.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return res.StatusCode
}

func (c *client) expect(status int, method, path string, body any, out any, headers ...string) {
	c.t.Helper()
	if got := c.do(method, path, body, out, headers...); got != status {
		c.t.Fatalf("%s %s: status %d, expected %d", method, path, got, status)
	}
}

func TestAccess(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	viper.Set("storage.uploads", filepath.Join(dir, "uploads"))
	viper.Set("brands.cache_dir", filepath.Join(dir, "brands"))
	db, err := database.Open(filepath.Join(dir, "sapik.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// A trip from before accounts, and the first-start invitation.
	trips := trip.NewRepository(db)
	orphan, err := trips.Create(ctx, trip.Input{Name: "Old trip", Currency: "EUR", Participants: []string{"Me"}}, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	store := auth.NewStore(db, time.Hour)
	first, err := store.CreateInvite(ctx, nil, "", true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	h, err := handlers.NewHandler(db)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(h).Router)
	defer server.Close()

	admin := newClient(t, server.URL)
	var me handlers.MeResponse
	admin.expect(200, "GET", "/api/v1/auth/me", nil, &me)
	if me.User != nil {
		t.Fatal("signed out at first")
	}
	admin.expect(401, "GET", "/api/v1/trips", nil, nil)

	// The administrator signs up and receives the old trip.
	admin.expect(400, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: first.Token, Email: "admin@example.com", Name: "Admin", Password: "short"}, nil)
	admin.expect(201, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: first.Token, Email: "Admin@Example.com", Name: "Admin", Password: "correct horse"}, &me)
	if me.User == nil || !me.User.Admin || me.User.Email != "admin@example.com" {
		t.Fatalf("admin not signed in: %+v", me)
	}
	admin.expect(400, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: first.Token, Email: "again@example.com", Name: "Again", Password: "correct horse"}, nil)
	var list []trip.Trip
	admin.expect(200, "GET", "/api/v1/trips", nil, &list)
	if len(list) != 1 || list[0].ID != orphan.ID || list[0].Role != "owner" {
		t.Fatalf("old trip not given to the admin: %+v", list)
	}

	// A friend is invited and sees nothing of the admin's.
	var inv auth.Invite
	admin.expect(201, "POST", "/api/v1/admin/invites", map[string]string{"note": "Caroline"}, &inv)
	friend := newClient(t, server.URL)
	friend.expect(200, "GET", "/api/v1/auth/invites/"+inv.Token, nil, nil)
	friend.expect(201, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: inv.Token, Email: "caro@example.com", Name: "Caroline", Password: "another secret"}, &me)
	if me.User.Admin {
		t.Fatal("an invited account is not an admin")
	}
	friend.expect(403, "GET", "/api/v1/admin/invites", nil, nil)
	friend.expect(200, "GET", "/api/v1/trips", nil, &list)
	if len(list) != 0 {
		t.Fatalf("friend sees trips: %+v", list)
	}
	friend.expect(404, "GET", "/api/v1/trips/"+orphan.ID.String(), nil, nil)

	// The admin creates a trip, is Alice, and shares Bob's link.
	var tr trip.Trip
	admin.expect(201, "POST", "/api/v1/trips", trip.Input{Name: "Corée", Currency: "EUR", Participants: []string{"Alice", "Bob"}}, &tr)
	alice, bob := tr.Participants[0].ID, tr.Participants[1].ID
	tripURL := "/api/v1/trips/" + tr.ID.String()
	admin.expect(200, "POST", tripURL+"/participants/"+alice.String()+"/claim", nil, &tr)
	if tr.Me == nil || *tr.Me != alice {
		t.Fatalf("admin is not Alice: %+v", tr.Me)
	}
	var link handlers.LinkResponse
	admin.expect(201, "POST", tripURL+"/participants/"+bob.String()+"/link", nil, &link)

	// Alice's personal expense, and a shared one.
	amount := 10.0
	var personal, shared struct {
		ID uuid.UUID `json:"id"`
	}
	admin.expect(201, "POST", tripURL+"/expenses", map[string]any{"title": "Souvenir", "date": "2026-10-01", "paidBy": alice, "currency": "EUR",
		"amount": amount, "splitMode": "equal", "shares": []map[string]any{{"participantId": alice, "value": 1}}}, &personal)
	admin.expect(201, "POST", tripURL+"/expenses", map[string]any{"title": "Dinner", "date": "2026-10-01", "paidBy": alice, "currency": "EUR",
		"amount": amount, "splitMode": "equal", "shares": []map[string]any{{"participantId": alice, "value": 1}, {"participantId": bob, "value": 1}}}, &shared)

	// A picture on the personal expense.
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("files", "receipt.png")
	_, _ = part.Write([]byte("\x89PNG\r\n\x1a\n0000"))
	_ = form.Close()
	req, _ := http.NewRequest("POST", server.URL+tripURL+"/expenses/"+personal.ID.String()+"/images", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := admin.http.Do(req)
	if err != nil || res.StatusCode != 201 {
		t.Fatalf("upload: %v %v", err, res.StatusCode)
	}
	var images []struct {
		ID uuid.UUID `json:"id"`
	}
	_ = json.NewDecoder(res.Body).Decode(&images)
	res.Body.Close()
	imageURL := "/api/v1/images/" + images[0].ID.String()

	// Bob opens his link without an account.
	guest := newClient(t, server.URL)
	guest.expect(404, "POST", "/api/v1/auth/join", map[string]string{"token": "wrong"}, nil)
	var joined handlers.JoinResponse
	guest.expect(200, "POST", "/api/v1/auth/join", map[string]string{"token": link.Token}, &joined)
	if joined.TripID != tr.ID || joined.ParticipantID != bob {
		t.Fatalf("join: %+v", joined)
	}
	guest.expect(200, "GET", "/api/v1/trips", nil, &list)
	if len(list) != 1 || list[0].Role != "member" || list[0].Me == nil || *list[0].Me != bob {
		t.Fatalf("guest trips: %+v", list)
	}
	var expenses []struct {
		ID uuid.UUID `json:"id"`
	}
	guest.expect(200, "GET", tripURL+"/expenses?viewer="+alice.String(), nil, &expenses)
	if len(expenses) != 1 || expenses[0].ID != shared.ID {
		t.Fatalf("guest sees personal expenses: %+v", expenses)
	}
	guest.expect(404, "GET", tripURL+"/expenses/"+personal.ID.String(), nil, nil)
	guest.expect(404, "DELETE", tripURL+"/expenses/"+personal.ID.String(), nil, nil)
	guest.expect(404, "GET", imageURL, nil, nil)
	admin.expect(200, "GET", imageURL, nil, nil)
	guest.expect(403, "PUT", tripURL, trip.Input{Name: "Mine", Currency: "EUR"}, nil)
	guest.expect(403, "POST", tripURL+"/participants/"+bob.String()+"/link", nil, nil)
	guest.expect(401, "POST", "/api/v1/trips", trip.Input{Name: "Mine", Currency: "EUR"}, nil)
	guest.expect(404, "GET", "/api/v1/trips/"+orphan.ID.String(), nil, nil)
	guest.expect(200, "GET", tripURL+"/balances", nil, nil)

	// Changes sent from another website are refused.
	admin.expect(403, "DELETE", tripURL+"/expenses/"+shared.ID.String(), nil, nil, "Origin", "https://evil.example")

	// A new link revokes the old one.
	var second handlers.LinkResponse
	admin.expect(201, "POST", tripURL+"/participants/"+bob.String()+"/link", nil, &second)
	guest.expect(401, "GET", "/api/v1/trips", nil, nil)
	guest.expect(404, "POST", "/api/v1/auth/join", map[string]string{"token": link.Token}, nil)

	// The friend opens the new link while signed in: Bob becomes their account.
	friend.expect(200, "POST", "/api/v1/auth/join", map[string]string{"token": second.Token}, nil)
	friend.expect(200, "GET", "/api/v1/trips", nil, &list)
	if len(list) != 1 || list[0].Me == nil || *list[0].Me != bob {
		t.Fatalf("friend is not Bob: %+v", list)
	}
	admin.expect(200, "GET", tripURL, nil, &tr)
	if tr.Participants[1].UserID == nil || tr.Participants[1].UserName != "Caroline" {
		t.Fatalf("Bob not linked to Caroline: %+v", tr.Participants[1])
	}
	admin.expect(409, "POST", tripURL+"/participants/"+bob.String()+"/claim", nil, nil)

	// Signing in and out.
	other := newClient(t, server.URL)
	other.expect(401, "POST", "/api/v1/auth/login", map[string]string{"email": "caro@example.com", "password": "wrong password"}, nil)
	other.expect(200, "POST", "/api/v1/auth/login", map[string]string{"email": "CARO@example.com", "password": "another secret"}, &me)
	if me.User == nil || me.User.Name != "Caroline" {
		t.Fatalf("login: %+v", me)
	}
	other.expect(204, "POST", "/api/v1/auth/logout", nil, nil)
	other.expect(200, "GET", "/api/v1/auth/me", nil, &me)
	if me.User != nil {
		t.Fatal("still signed in after logout")
	}

	// Changing the password signs out the other sessions.
	other.expect(200, "POST", "/api/v1/auth/login", map[string]string{"email": "caro@example.com", "password": "another secret"}, nil)
	friend.expect(401, "POST", "/api/v1/auth/password", map[string]string{"current": "nope", "password": "a new secret"}, nil)
	friend.expect(204, "POST", "/api/v1/auth/password", map[string]string{"current": "another secret", "password": "a new secret"}, nil)
	other.expect(401, "GET", "/api/v1/trips", nil, nil)
	friend.expect(200, "GET", "/api/v1/trips", nil, nil)

	// Too many wrong passwords are slowed down.
	limited := newClient(t, server.URL)
	status := 0
	for i := 0; i < 12; i++ {
		status = limited.do("POST", "/api/v1/auth/login", map[string]string{"email": fmt.Sprintf("x%d@example.com", i%2), "password": "wrong password"}, nil)
	}
	if status != http.StatusTooManyRequests {
		t.Fatalf("no rate limit, last status %d", status)
	}
}
