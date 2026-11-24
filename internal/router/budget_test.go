package router

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/activity"
	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/budget"
	"github.com/Zapharaos/sapik-backend/internal/database"
	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/handlers"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
	"github.com/spf13/viper"
)

func TestBudget(t *testing.T) {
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

	ana := newClient(t, server.URL)
	ana.expect(201, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: invite.Token, Email: "ana@example.com", Name: "Ana", Password: "correct horse"}, nil)
	var tr trip.Trip
	ana.expect(201, "POST", "/api/v1/trips", trip.Input{Name: "Rome", Currency: "EUR", Participants: []string{"Ana", "Bob"}}, &tr)
	a, b := tr.Participants[0].ID, tr.Participants[1].ID
	restaurant, hotel, shopping := tr.Categories[0].ID, tr.Categories[3].ID, tr.Categories[6].ID
	tripURL := "/api/v1/trips/" + tr.ID.String()
	ana.expect(200, "POST", tripURL+"/participants/"+a.String()+"/claim", nil, nil)
	var link handlers.LinkResponse
	ana.expect(201, "POST", tripURL+"/participants/"+b.String()+"/link", nil, &link)
	bob := newClient(t, server.URL)
	bob.expect(200, "POST", "/api/v1/auth/join", map[string]string{"token": link.Token}, nil)

	ptr := func(v float64) *float64 { return &v }
	both := []expense.ShareInput{{ParticipantID: a, Value: 1}, {ParticipantID: b, Value: 1}}
	// Dinner 40 (20 each), hotel 100, Bob's own souvenir 10, a transfer that counts nowhere.
	ana.expect(201, "POST", tripURL+"/expenses", expense.Input{Title: "Dinner", Date: "2026-10-20", PaidBy: a, Amount: ptr(40), Shares: both, CategoryIDs: []uuid.UUID{restaurant}}, nil)
	// Tags are declared in the trip (by its owner), one per name.
	var rome, centre trip.Tag
	ana.expect(201, "POST", tripURL+"/tags", trip.TagInput{Name: "  Rome "}, &rome)
	ana.expect(201, "POST", tripURL+"/tags", trip.TagInput{Name: "Centre"}, &centre)
	ana.expect(409, "POST", tripURL+"/tags", trip.TagInput{Name: "rome"}, nil)
	bob.expect(403, "POST", tripURL+"/tags", trip.TagInput{Name: "Bob's"}, nil)
	if rome.Name != "Rome" {
		t.Fatalf("tag name: %q", rome.Name)
	}

	// One category at most, several tags of the trip.
	ana.expect(400, "POST", tripURL+"/expenses", expense.Input{Title: "Hotel", Date: "2026-10-20", PaidBy: a, Amount: ptr(100), Shares: both, CategoryIDs: []uuid.UUID{hotel, restaurant}}, nil)
	ana.expect(400, "POST", tripURL+"/expenses", expense.Input{Title: "Hotel", Date: "2026-10-20", PaidBy: a, Amount: ptr(100), Shares: both, TagIDs: []uuid.UUID{uuid.New()}}, nil)
	var hotelExpense expense.Expense
	ana.expect(201, "POST", tripURL+"/expenses", expense.Input{Title: "Hotel", Date: "2026-10-20", PaidBy: a, Amount: ptr(100), Shares: both, CategoryIDs: []uuid.UUID{hotel},
		TagIDs: []uuid.UUID{centre.ID, rome.ID, rome.ID}}, &hotelExpense)
	if len(hotelExpense.TagIDs) != 2 || hotelExpense.TagIDs[0] != rome.ID || hotelExpense.TagIDs[1] != centre.ID {
		t.Fatalf("tags: %v", hotelExpense.TagIDs)
	}
	// Removing a tag takes it off its expenses.
	ana.expect(204, "DELETE", tripURL+"/tags/"+centre.ID.String(), nil, nil)
	ana.expect(200, "GET", tripURL+"/expenses/"+hotelExpense.ID.String(), nil, &hotelExpense)
	if len(hotelExpense.TagIDs) != 1 || hotelExpense.TagIDs[0] != rome.ID {
		t.Fatalf("tags after removing one: %v", hotelExpense.TagIDs)
	}
	bob.expect(201, "POST", tripURL+"/expenses", expense.Input{Title: "Souvenir", Date: "2026-10-21", PaidBy: b, Amount: ptr(10),
		Shares: []expense.ShareInput{{ParticipantID: b, Value: 1}}, CategoryIDs: []uuid.UUID{shopping}}, nil)
	bob.expect(201, "POST", tripURL+"/expenses", expense.Input{Title: "Back", Type: expense.TypeTransfer, Date: "2026-10-22", PaidBy: b, Amount: ptr(70),
		Shares: []expense.ShareInput{{ParticipantID: a, Value: 1}}}, nil)

	// Only the owner sets the group's budget.
	group := budget.Input{Total: ptr(300), Categories: map[uuid.UUID]float64{restaurant: 50}}
	bob.expect(403, "PUT", tripURL+"/budget/group", group, nil)
	bad := budget.Input{Categories: map[uuid.UUID]float64{uuid.New(): 10}}
	ana.expect(400, "PUT", tripURL+"/budget/group", bad, nil)
	var rep budget.Report
	ana.expect(200, "PUT", tripURL+"/budget/group", group, &rep)
	// Shared spending: 40 + 100, each expense in full in its category.
	if rep.Group.Total.Budget != 300 || rep.Group.Total.Spent != 140 || len(rep.Group.Categories) != 1 ||
		*rep.Group.Categories[0].CategoryID != restaurant || rep.Group.Categories[0].Budget != 50 || rep.Group.Categories[0].Spent != 40 {
		t.Fatalf("group budget: %+v", rep.Group)
	}

	// Bob's own: his share (20 + 50) and his souvenir.
	bob.expect(200, "PUT", tripURL+"/budget/mine", budget.Input{Total: ptr(100), Categories: map[uuid.UUID]float64{shopping: 15}}, &rep)
	if rep.Mine == nil || rep.Mine.Total.Budget != 100 || rep.Mine.Total.Spent != 80 || rep.Mine.Categories[0].Spent != 10 ||
		rep.Group.Total.Budget != 300 {
		t.Fatalf("Bob's budget: %+v", rep)
	}
	// Private: Ana sees the group's and her own (none set), not Bob's.
	ana.expect(200, "GET", tripURL+"/budget", nil, &rep)
	if rep.Mine == nil || rep.Mine.Total.Budget != 0 || rep.Mine.Total.Spent != 70 || len(rep.Mine.Categories) != 0 {
		t.Fatalf("Ana's budget: %+v", rep.Mine)
	}

	// Without a total, the category budgets add up to one, against the spending in those categories.
	bob.expect(200, "PUT", tripURL+"/budget/mine", budget.Input{Categories: map[uuid.UUID]float64{shopping: 15, restaurant: 40}}, &rep)
	if !rep.Mine.Derived || rep.Mine.Total.Budget != 55 || rep.Mine.Total.Spent != 30 || rep.Mine.Elsewhere != 50 {
		t.Fatalf("derived total: %+v", rep.Mine)
	}

	// Removing a budget: zero or missing.
	ana.expect(200, "PUT", tripURL+"/budget/group", budget.Input{Total: ptr(250)}, &rep)
	if rep.Group.Total.Budget != 250 || len(rep.Group.Categories) != 0 {
		t.Fatalf("group budget after change: %+v", rep.Group)
	}

	// The group's budget is in the history, Bob's not.
	var list []activity.Entry
	ana.expect(200, "GET", tripURL+"/activity?limit=3", nil, &list)
	if list[0].Action != activity.BudgetUpdated || len(list[0].Changes) != 2 ||
		list[0].Changes[0] != (activity.Change{Field: "budget", From: "300.00 EUR", To: "250.00 EUR"}) {
		t.Fatalf("history: %+v", list[0])
	}
	for _, e := range list {
		if e.Action == activity.BudgetUpdated && e.ActorName == "Bob" {
			t.Fatal("a participant's own budget is private")
		}
	}
}
