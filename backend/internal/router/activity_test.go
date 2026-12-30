package router

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/activity"
	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/database"
	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/handlers"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/spf13/viper"
)

func TestActivity(t *testing.T) {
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

	// Ana owns the trip; Bob and Cy come with their links.
	ana := newClient(t, server.URL)
	ana.expect(201, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: invite.Token, Email: "ana@example.com", Name: "Ana", Password: "correct horse"}, nil)
	var tr trip.Trip
	ana.expect(201, "POST", "/api/v1/trips", trip.Input{Name: "Rome", Currency: "EUR", Participants: []string{"Ana", "Bob", "Cy"}}, &tr)
	a, b, c := tr.Participants[0].ID, tr.Participants[1].ID, tr.Participants[2].ID
	tripURL := "/api/v1/trips/" + tr.ID.String()
	ana.expect(200, "POST", tripURL+"/participants/"+a.String()+"/claim", nil, nil)
	join := func(id string) *client {
		var link handlers.LinkResponse
		ana.expect(201, "POST", tripURL+"/participants/"+id+"/link", nil, &link)
		guest := newClient(t, server.URL)
		guest.expect(200, "POST", "/api/v1/auth/join", map[string]string{"token": link.Token}, nil)
		return guest
	}
	bob, cy := join(b.String()), join(c.String())

	// Ana pays a dinner for herself and Bob; Bob corrects the amount.
	ptr := func(v float64) *float64 { return &v }
	in := expense.Input{Title: "Dinner", Date: "2026-10-20", PaidBy: a, Amount: ptr(40),
		Shares: []expense.ShareInput{{ParticipantID: a, Value: 1}, {ParticipantID: b, Value: 1}}}
	var dinner expense.Expense
	ana.expect(201, "POST", tripURL+"/expenses", in, &dinner)
	in.Amount = ptr(45)
	bob.expect(200, "PUT", tripURL+"/expenses/"+dinner.ID.String(), in, nil)
	// Saving it unchanged leaves no entry.
	bob.expect(200, "PUT", tripURL+"/expenses/"+dinner.ID.String(), in, nil)
	ana.expect(200, "PUT", tripURL+"/participants/"+c.String(), trip.ParticipantInput{Name: "Cyril"}, nil)

	var list []activity.Entry
	bob.expect(200, "GET", tripURL+"/activity", nil, &list)
	// Newest first: rename, update, creation, Cy and Bob joining, links, claim, trip.
	if len(list) < 4 || list[0].Action != activity.ParticipantUpdated || list[1].Action != activity.ExpenseUpdated ||
		list[2].Action != activity.ExpenseCreated {
		t.Fatalf("unexpected history: %+v", list)
	}
	update := list[1]
	if update.ActorName != "Bob" || update.Subject != "Dinner" || len(update.Changes) != 1 ||
		update.Changes[0] != (activity.Change{Field: "amount", From: "40.00 EUR", To: "45.00 EUR"}) {
		t.Fatalf("update entry: %+v", update)
	}
	if created := list[2]; created.ActorName != "Ana" || created.Changes[0].Field != "title" || created.Changes[0].To != "Dinner" {
		t.Fatalf("creation entry: %+v", created)
	}
	if list[0].Changes[0] != (activity.Change{Field: "name", From: "Cy", To: "Cyril"}) {
		t.Fatalf("rename entry: %+v", list[0])
	}

	// Cy is not part of the dinner: none of its entries.
	cy.expect(200, "GET", tripURL+"/activity", nil, &list)
	for _, e := range list {
		if e.ExpenseID != nil {
			t.Fatalf("Cy sees an entry about the dinner: %+v", e)
		}
	}
	if len(list) == 0 || list[0].Action != activity.ParticipantUpdated {
		t.Fatalf("Cy should see the trip entries: %+v", list)
	}

	// The history of one expense, its deletion included.
	ana.expect(204, "DELETE", tripURL+"/expenses/"+dinner.ID.String(), nil, nil)
	ana.expect(200, "GET", tripURL+"/activity?expense="+dinner.ID.String(), nil, &list)
	if len(list) != 3 || list[0].Action != activity.ExpenseDeleted || list[2].Action != activity.ExpenseCreated {
		t.Fatalf("expense history: %+v", list)
	}

	// Paging.
	ana.expect(200, "GET", tripURL+"/activity?limit=2", nil, &list)
	var older []activity.Entry
	ana.expect(200, "GET", tripURL+"/activity?limit=2&before="+list[1].At.Format(time.RFC3339Nano), nil, &older)
	if len(list) != 2 || len(older) != 2 || !older[0].At.Before(list[1].At) {
		t.Fatalf("paging: %+v then %+v", list, older)
	}
}
