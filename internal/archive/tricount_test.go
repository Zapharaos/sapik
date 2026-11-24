package archive

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

func TestTricountKey(t *testing.T) {
	for link, want := range map[string]string{
		"https://tricount.com/tISWyMCgrIMgFuxudZ":        "tISWyMCgrIMgFuxudZ",
		" https://www.tricount.com/fr/tAbCdEf12345?x=1 ": "tAbCdEf12345",
		"tAbCdEf12345": "tAbCdEf12345",
		"https://tricount.com/?public_identifier_token=tKey123456": "tKey123456",
	} {
		if got, err := TricountKey(link); err != nil || got != want {
			t.Errorf("%q: got %q, %v", link, got, err)
		}
	}
	for _, link := range []string{"https://evil.com/tAbCdEf12345", "https://tricount.com/", "not a link", "https://tricount.com/a/../b c"} {
		if _, err := TricountKey(link); err == nil {
			t.Errorf("%q should be refused", link)
		}
	}
}

// member and entry build a registry the way Tricount returns it.
func member(id int, name string) map[string]any {
	return map[string]any{"RegistryMembershipNonUser": map[string]any{"id": id, "alias": map[string]any{"display_name": name}}}
}

func allocation(m map[string]any, local, base string, ratio any) map[string]any {
	a := map[string]any{"membership": m, "amount": map[string]any{"currency": "EUR", "value": base},
		"amount_local": map[string]any{"currency": "", "value": local}, "type": "AMOUNT"}
	if ratio != nil {
		a["type"], a["share_ratio"] = "RATIO", ratio
	}
	return a
}

func entry(kind, title, currency, local, base, date string, payer map[string]any, allocations ...map[string]any) map[string]any {
	for _, a := range allocations {
		a["amount_local"].(map[string]any)["currency"] = currency
	}
	return map[string]any{"RegistryEntry": map[string]any{
		"status": "ACTIVE", "type_transaction": kind, "description": title, "date": date,
		"amount":           map[string]any{"currency": "EUR", "value": base},
		"amount_local":     map[string]any{"currency": currency, "value": local},
		"membership_owned": payer, "allocations": allocations, "category": "UNCATEGORIZED", "attachment": []any{},
	}}
}

func registryJSON() map[string]any {
	alex, brian, julia := member(1, "Alex"), member(2, "Brian"), member(3, "Julia")
	hotel := entry("NORMAL", "Hotel", "EUR", "-85.00", "-85.00", "2024-07-02 10:00:00.000000", alex,
		allocation(alex, "-20.00", "-20.00", 1), allocation(julia, "-20.00", "-20.00", 1),
		allocation(brian, "-25.00", "-25.00", nil), allocation(member(4, "Thomas"), "-20.00", "-20.00", 1))
	hotel["RegistryEntry"].(map[string]any)["category"] = "ACCOMMODATION"
	hotel["RegistryEntry"].(map[string]any)["attachment"] = []any{map[string]any{"urls": []any{map[string]any{"url": "https://files.example.com/a/receipt.jpg?sig=1"}}}}
	sushi := entry("NORMAL", "Sushi", "JPY", "-3000", "-18.30", "2024-07-01 12:00:00.000000", brian,
		allocation(alex, "-1000", "-6.10", 1), allocation(brian, "-1000", "-6.10", 1), allocation(julia, "-1000", "-6.10", 1))
	custom := "Street food"
	sushi["RegistryEntry"].(map[string]any)["category_custom"] = custom
	taxi := entry("NORMAL", "Taxi", "EUR", "-30.00", "-30.00", "2024-07-03 08:00:00.000000", julia,
		allocation(alex, "-10.00", "-10.00", 2), allocation(julia, "-20.00", "-20.00", 4))
	taxiSouvenirs := "souvenirs"
	taxi["RegistryEntry"].(map[string]any)["category_custom"] = taxiSouvenirs
	back := entry("BALANCE", "Payback", "EUR", "-40.00", "-40.00", "2024-07-04 08:00:00.000000", brian,
		allocation(alex, "-40.00", "-40.00", nil))
	refund := entry("INCOME", "Refund", "EUR", "30.00", "30.00", "2024-07-05 08:00:00.000000", alex,
		allocation(alex, "10.00", "10.00", 1), allocation(julia, "20.00", "20.00", 1))
	deleted := entry("NORMAL", "Gone", "EUR", "-5.00", "-5.00", "2024-07-05 08:00:00.000000", alex, allocation(alex, "-5.00", "-5.00", 1))
	deleted["RegistryEntry"].(map[string]any)["status"] = "DELETED"
	return map[string]any{"Response": []any{map[string]any{"Registry": map[string]any{
		"currency": "EUR", "title": "City trip", "emoji": "🏙️",
		"memberships":        []any{alex, brian, julia},
		"all_registry_entry": []any{hotel, sushi, taxi, back, refund, deleted},
	}}}}
}

func TestTricountFetch(t *testing.T) {
	var gotKey, gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/session-registry-installation":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if !strings.Contains(body["client_public_key"], "BEGIN RSA PUBLIC KEY") || r.Header.Get("app-id") != body["app_installation_uuid"] {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"Response":[{"Id":{"id":1}},{"Token":{"token":"session"}},{"UserPerson":{"id":42}}]}`))
		case r.URL.Path == "/v1/user/42/registry":
			gotKey, gotAuth = r.URL.Query().Get("public_identifier_token"), r.Header.Get("X-Bunq-Client-Authentication")
			if gotKey == "tUnknown123" {
				_, _ = w.Write([]byte(`{"Response":[]}`))
				return
			}
			_ = json.NewEncoder(w).Encode(registryJSON())
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	tc := &Tricount{BaseURL: server.URL, Client: server.Client()}
	a, err := tc.Fetch(context.Background(), "tKey123456")
	if err != nil {
		t.Fatal(err)
	}
	if gotKey != "tKey123456" || gotAuth != "session" {
		t.Fatalf("registry asked with key %q and token %q", gotKey, gotAuth)
	}
	if _, err := tc.Fetch(context.Background(), "tUnknown123"); err != ErrTricountNotFound {
		t.Fatalf("unknown key: %v", err)
	}

	if a.Trip.Name != "City trip" || a.Trip.Emoji != "🏙️" || a.Trip.Currency != "EUR" || a.Trip.AltCurrency != "JPY" ||
		a.Trip.StartDate != "2024-07-01" || a.Trip.EndDate != "2024-07-05" {
		t.Fatalf("trip: %+v", a.Trip)
	}
	// Thomas only appears in an allocation; the custom category is added.
	if len(a.Trip.Participants) != 4 || a.Trip.Participants[3].Name != "Thomas" {
		t.Fatalf("participants: %+v", a.Trip.Participants)
	}
	if last := a.Trip.Categories[len(a.Trip.Categories)-1]; last.Name != "Street food" {
		t.Fatalf("custom category missing: %+v", a.Trip.Categories)
	}

	// Sushi, hotel, taxi, payback, two refund transfers (the deleted one is left out).
	titles := []string{}
	for _, x := range a.Expenses {
		titles = append(titles, x.Title)
	}
	if strings.Join(titles, ",") != "Sushi,Hotel,Taxi,Payback,Refund" {
		t.Fatalf("expenses: %v", titles)
	}

	// Build them into a trip created from the archive.
	in, participants, categories, err := a.TripInput()
	if err != nil {
		t.Fatal(err)
	}
	tr := trip.Trip{ID: uuid.New(), Currency: in.Currency}
	for range participants {
		tr.Participants = append(tr.Participants, trip.Participant{ID: uuid.New()})
	}
	for range categories {
		tr.Categories = append(tr.Categories, trip.Category{ID: uuid.New()})
	}
	pm, cm := a.Refs(tr)
	p := func(i int) uuid.UUID { return tr.Participants[i].ID }
	built := []expense.Expense{}
	for _, x := range a.Expenses {
		e, err := x.Build(tr, pm, cm, nil)
		if err != nil {
			t.Fatalf("%s: %v", x.Title, err)
		}
		built = append(built, e)
	}

	sushi := built[0]
	if sushi.Currency != "JPY" || sushi.Amount != 3000 || sushi.AltCurrency != "EUR" || sushi.AltAmount != 18.3 ||
		sushi.BaseAmount != 18.3 || sushi.SplitMode != expense.SplitEqual || len(sushi.Shares) != 3 ||
		len(sushi.CategoryIDs) != 1 || sushi.CategoryIDs[0] != tr.Categories[len(tr.Categories)-1].ID {
		t.Fatalf("sushi: %+v", sushi)
	}
	hotel := built[1]
	if hotel.SplitMode != expense.SplitAmounts || len(hotel.Shares) != 4 || hotel.Shares[2].Owed != 25 ||
		len(a.Expenses[1].Attachments) != 1 || a.Expenses[1].Attachments[0].Filename != "receipt.jpg" ||
		hotel.CategoryIDs[0] != tr.Categories[3].ID {
		t.Fatalf("hotel: %+v %+v", hotel, a.Expenses[1].Attachments)
	}
	// A custom category named like a default one is that one.
	if taxi := built[2]; len(taxi.CategoryIDs) != 1 || taxi.CategoryIDs[0] != tr.Categories[8].ID {
		t.Fatalf("taxi category: %+v", taxi.CategoryIDs)
	}
	if taxi := built[2]; taxi.SplitMode != expense.SplitShares || taxi.Shares[0].Owed != 10 || taxi.Shares[1].Owed != 20 {
		t.Fatalf("taxi: %+v", taxi)
	}
	if back := built[3]; back.Type != expense.TypeTransfer || back.PaidBy != p(1) || back.Shares[0].ParticipantID != p(0) || back.Amount != 40 {
		t.Fatalf("payback: %+v", back)
	}
	// Alex received 30, of which 20 belong to Julia: Julia is owed 20 by Alex.
	if refund := built[4]; refund.Type != expense.TypeTransfer || refund.PaidBy != p(2) ||
		refund.Shares[0].ParticipantID != p(0) || refund.Amount != 20 {
		t.Fatalf("refund: %+v", refund)
	}
	if len(built) != 5 {
		t.Fatalf("expected 5 expenses, got %d", len(built))
	}
}

func TestDownloadRefusesPrivateAddresses(t *testing.T) {
	for _, u := range []string{"http://example.com/a.jpg", "https://127.0.0.1/a.jpg", "https://10.0.0.1/a.jpg", "https://100.100.1.1/a.jpg"} {
		if rc, err := Download(context.Background(), u, 1<<20); err == nil {
			rc.Close()
			t.Errorf("%s should be refused", u)
		}
	}
}
