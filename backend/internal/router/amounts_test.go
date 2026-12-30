package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
	"github.com/spf13/viper"
)

// newTrip creates a trip in EUR with two participants, and returns its URL.
func (s *securityTest) newTrip() (trip.Trip, string) {
	s.t.Helper()
	var tr trip.Trip
	s.admin.expect(201, "POST", "/api/v1/trips", trip.Input{Name: "Trip", Currency: "EUR", Participants: []string{"Ana", "Bob"}}, &tr)
	return tr, "/api/v1/trips/" + tr.ID.String()
}

// paid is an expense of a participant for others.
func paid(by uuid.UUID, amount float64, currency string, sharers ...uuid.UUID) expense.Input {
	in := expense.Input{Title: "Dinner", Date: "2026-10-01", PaidBy: by, Currency: currency, Amount: &amount}
	for _, id := range sharers {
		in.Shares = append(in.Shares, expense.ShareInput{ParticipantID: id, Value: 1})
	}
	return in
}

// A currency change converts every expense, or changes nothing.
func TestCurrencyChangeIsAllOrNothing(t *testing.T) {
	// No provider answers: only the expense with both amounts typed can be converted.
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer provider.Close()
	for _, key := range []string{"rates.live_url", "rates.daily_url", "rates.fallback_url"} {
		old := viper.Get(key)
		viper.Set(key, provider.URL)
		defer viper.Set(key, old)
	}
	s := newSecurityTest(t)
	tr, url := s.newTrip()
	ana, bob := tr.Participants[0].ID, tr.Participants[1].ID
	// Two amounts typed: convertible to JPY without any provider.
	yen := 16000.0
	manual := paid(ana, 100, "EUR", ana, bob)
	manual.AltCurrency, manual.AltAmount = "JPY", &yen
	s.admin.expect(201, "POST", url+"/expenses", manual, nil)
	var other expense.Expense
	s.admin.expect(201, "POST", url+"/expenses", paid(ana, 100, "EUR", ana, bob), &other)

	s.admin.expect(502, "PUT", url, trip.Input{Name: "Renamed", Currency: "JPY"}, nil)
	var after trip.Trip
	var balances expense.Balances
	s.admin.expect(200, "GET", url, nil, &after)
	s.admin.expect(200, "GET", url+"/balances", nil, &balances)
	if after.Currency != "EUR" || after.Name != "Trip" || balances.Balances[0].Paid != 200 {
		t.Fatalf("half changed: %s %s, %+v", after.Name, after.Currency, balances)
	}

	s.admin.expect(204, "DELETE", url+"/expenses/"+other.ID.String(), nil, nil)
	s.admin.expect(200, "PUT", url, trip.Input{Name: "Renamed", Currency: "JPY"}, &after)
	s.admin.expect(200, "GET", url+"/balances", nil, &balances)
	if after.Currency != "JPY" || balances.Balances[0].Paid != 16000 {
		t.Fatalf("not converted: %s, %+v", after.Currency, balances)
	}
}

// Amounts whose sums JSON could no longer hold are refused.
func TestAmountsAreBounded(t *testing.T) {
	s := newSecurityTest(t)
	tr, url := s.newTrip()
	ana, bob := tr.Participants[0].ID, tr.Participants[1].ID
	s.admin.expect(400, "POST", url+"/expenses", paid(ana, 1e308, "EUR", ana, bob), nil)
	shares := paid(ana, 10, "EUR", ana, bob)
	shares.SplitMode, shares.Shares[0].Value, shares.Shares[1].Value = expense.SplitShares, 1e308, 1e308
	s.admin.expect(400, "POST", url+"/expenses", shares, nil)
	s.admin.expect(400, "PUT", url+"/budget/group", map[string]any{"total": 1e308}, nil)
	s.admin.expect(400, "PUT", url+"/budget/group", map[string]any{"categories": map[string]float64{tr.Categories[0].ID.String(): 1e308}}, nil)
	s.admin.expect(201, "POST", url+"/expenses", paid(ana, 1e12, "EUR", ana, bob), nil)
	s.admin.expect(200, "GET", url+"/balances", nil, &expense.Balances{})
}
