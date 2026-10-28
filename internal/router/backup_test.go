package router

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/database"
	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/handlers"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
	"github.com/spf13/viper"
)

// TestBackupRoundTrip backs a trip up and imports it back, with and without its attachments.
func TestBackupRoundTrip(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	viper.Set("storage.uploads", filepath.Join(dir, "uploads"))
	viper.Set("brands.cache_dir", filepath.Join(dir, "brands"))
	db, err := database.Open(filepath.Join(dir, "sapik.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	invite, err := auth.NewStore(db, time.Hour).CreateInvite(ctx, nil, "", true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h, err := handlers.NewHandler(db)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(h).Router)
	defer server.Close()

	c := newClient(t, server.URL)
	c.expect(201, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: invite.Token, Email: "a@example.com", Name: "A", Password: "correct horse"}, nil)

	var source trip.Trip
	c.expect(201, "POST", "/api/v1/trips", trip.Input{Name: "Japon", Emoji: "🗾", Currency: "EUR", AltCurrency: "JPY",
		Participants: []string{"Ana", "Bob", "Cy"}}, &source)
	ana, bob, cy := source.Participants[0].ID, source.Participants[1].ID, source.Participants[2].ID
	tripURL := "/api/v1/trips/" + source.ID.String()
	ptr := func(v float64) *float64 { return &v }

	var dinner expense.Expense
	c.expect(201, "POST", tripURL+"/expenses", expense.Input{Title: "Ramen", Date: "2026-10-20T19:30:00+09:00", PaidBy: ana,
		Currency: "JPY", Amount: ptr(6000), AltCurrency: "EUR", AltAmount: ptr(36.5), SplitMode: expense.SplitAmounts,
		Shares:      []expense.ShareInput{{ParticipantID: ana, Value: 2500}, {ParticipantID: bob, Value: 3500}},
		CategoryIDs: []uuid.UUID{source.Categories[0].ID}, PaymentMethod: expense.PaymentCash, Notes: "Ichiran"}, &dinner)
	c.expect(201, "POST", tripURL+"/expenses", expense.Input{Title: "Back", Type: expense.TypeTransfer, Date: "2026-10-21", PaidBy: bob,
		Amount: ptr(10), Shares: []expense.ShareInput{{ParticipantID: cy, Value: 1}}}, nil)

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("files", "ticket.png")
	_, _ = part.Write([]byte("\x89PNG\r\n\x1a\n0000"))
	_ = form.WriteField("kinds", "receipt")
	_ = form.Close()
	req, _ := http.NewRequest("POST", server.URL+tripURL+"/expenses/"+dinner.ID.String()+"/images", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	if res, err := c.http.Do(req); err != nil || res.StatusCode != 201 {
		t.Fatalf("upload: %v", err)
	}

	// The account is Ana, who also has a personal expense.
	c.expect(200, "POST", tripURL+"/participants/"+ana.String()+"/claim", nil, nil)
	c.expect(201, "POST", tripURL+"/expenses", expense.Input{Title: "Souvenir", Date: "2026-10-22", PaidBy: ana,
		Amount: ptr(5), Shares: []expense.ShareInput{{ParticipantID: ana, Value: 1}}}, nil)

	backup := func(query string) []byte {
		res, err := c.http.Get(server.URL + tripURL + "/backup" + query)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("backup: %v", err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		return data
	}
	restore := func(data []byte, files string) handlers.ImportResult {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, _ := form.CreateFormFile("file", "backup.zip")
		_, _ = part.Write(data)
		if files != "" {
			_ = form.WriteField("files", files)
		}
		_ = form.Close()
		var result handlers.ImportResult
		c.expect(201, "POST", "/api/v1/trips/import", &body, &result, "Content-Type", form.FormDataContentType())
		return result
	}

	result := restore(backup(""), "")
	copied := result.Trip
	if copied.Me == nil {
		t.Fatal("the importer should be the participant they were")
	}
	if copied.ID == source.ID || copied.Name != "Japon" || copied.Emoji != "🗾" || copied.AltCurrency != "JPY" ||
		len(copied.Participants) != 3 || copied.Participants[2].Name != "Cy" || copied.Role != "owner" {
		t.Fatalf("trip not restored: %+v", copied)
	}
	if result.Imported != 3 || len(result.Skipped) != 0 || result.Attachments != 1 || result.FailedAttachments != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}

	var list []expense.Expense
	c.expect(200, "GET", "/api/v1/trips/"+copied.ID.String()+"/expenses", nil, &list)
	// As Ana: her personal expense and the ramen, not the transfer between Bob and Cy.
	if len(list) != 2 || !list[0].Personal {
		t.Fatalf("expected the souvenir and the ramen, got %d", len(list))
	}
	ramen := list[1]
	if ramen.Title != "Ramen" || ramen.Date != dinner.Date || ramen.Currency != "JPY" || ramen.Amount != 6000 ||
		ramen.AltAmount != 36.5 || ramen.BaseAmount != dinner.BaseAmount || ramen.SplitMode != expense.SplitAmounts ||
		ramen.PaymentMethod != expense.PaymentCash || ramen.Notes != "Ichiran" || len(ramen.Shares) != 2 ||
		ramen.Shares[1].ParticipantID != copied.Participants[1].ID || ramen.Shares[1].Owed != 3500 ||
		len(ramen.CategoryIDs) != 1 || ramen.CategoryIDs[0] != copied.Categories[0].ID {
		t.Fatalf("expense not restored: %+v", ramen)
	}
	if len(ramen.Images) != 1 || ramen.Images[0].Kind != expense.AttachmentReceipt || ramen.Images[0].Size != 12 {
		t.Fatalf("attachment not restored: %+v", ramen.Images)
	}
	// Without being anyone, the owner sees every shared expense.
	c.expect(200, "DELETE", "/api/v1/trips/"+copied.ID.String()+"/participants/"+copied.Participants[0].ID.String()+"/claim", nil, nil)
	c.expect(200, "GET", "/api/v1/trips/"+copied.ID.String()+"/expenses", nil, &list)
	if back := list[0]; len(list) != 2 || back.Type != expense.TypeTransfer || back.PaidBy != copied.Participants[1].ID ||
		back.Shares[0].ParticipantID != copied.Participants[2].ID {
		t.Fatalf("transfer not restored: %+v", back)
	}

	// Without the files, in the backup or at import.
	if r := restore(backup("?files=false"), ""); r.Attachments != 0 || r.Imported != 3 {
		t.Fatalf("backup without files: %+v", r)
	}
	if r := restore(backup(""), "false"); r.Attachments != 0 || r.Imported != 3 {
		t.Fatalf("import without files: %+v", r)
	}

	// Not a backup.
	var junk bytes.Buffer
	form = multipart.NewWriter(&junk)
	part, _ = form.CreateFormFile("file", "notes.txt")
	_, _ = part.Write([]byte("hello"))
	_ = form.Close()
	c.expect(400, "POST", "/api/v1/trips/import", &junk, nil, "Content-Type", form.FormDataContentType())
}
