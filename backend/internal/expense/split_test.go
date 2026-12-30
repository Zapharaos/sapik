package expense

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/rates"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

func sumOwed(shares []Share) float64 {
	total := 0.0
	for _, s := range shares {
		total += s.Owed
	}
	return math.Round(total*100) / 100
}

func TestComputeSharesEqualStaysEqual(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	shares, err := ComputeShares(SplitEqual, 100, "EUR", []ShareInput{{a, 1}, {b, 1}, {c, 1}})
	if err != nil {
		t.Fatal(err)
	}
	if got := sumOwed(shares); got != 100 {
		t.Fatalf("owed sum = %v, want 100", got)
	}
	if shares[0].Owed != shares[1].Owed || shares[1].Owed != shares[2].Owed || shares[0].Owed != 33.333333 {
		t.Fatalf("an equal split must give equal shares: %+v", shares)
	}

	// 2.47 for two: 1.235 each, not 1.24 and 1.23.
	shares, _ = ComputeShares(SplitEqual, 2.47, "EUR", []ShareInput{{a, 1}, {b, 1}})
	if shares[0].Owed != 1.235 || shares[1].Owed != 1.235 {
		t.Fatalf("unexpected split %+v", shares)
	}
}

func TestComputeSharesEqualSkipsUnselected(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	shares, err := ComputeShares(SplitEqual, 10, "EUR", []ShareInput{{a, 1}, {b, 0}})
	if err != nil {
		t.Fatal(err)
	}
	if len(shares) != 1 || shares[0].Owed != 10 {
		t.Fatalf("unexpected split %+v", shares)
	}
}

func TestComputeSharesZeroDecimalCurrency(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	shares, err := ComputeShares(SplitEqual, 1000, "JPY", []ShareInput{{a, 1}, {b, 1}, {c, 1}})
	if err != nil {
		t.Fatal(err)
	}
	if shares[0].Owed != 333.333333 || shares[1].Owed != 333.333333 || shares[2].Owed != 333.333333 {
		t.Fatalf("unexpected split %+v", shares)
	}
}

func TestComputeSharesParts(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	shares, err := ComputeShares(SplitShares, 90, "EUR", []ShareInput{{a, 2}, {b, 1}})
	if err != nil {
		t.Fatal(err)
	}
	if shares[0].Owed != 60 || shares[1].Owed != 30 {
		t.Fatalf("unexpected split %+v", shares)
	}
}

func TestComputeSharesPercent(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	if _, err := ComputeShares(SplitPercent, 50, "EUR", []ShareInput{{a, 70}, {b, 20}}); err == nil {
		t.Fatal("expected an error when percentages do not add up to 100")
	}
	shares, err := ComputeShares(SplitPercent, 50, "EUR", []ShareInput{{a, 70}, {b, 30}})
	if err != nil {
		t.Fatal(err)
	}
	if shares[0].Owed != 35 || shares[1].Owed != 15 {
		t.Fatalf("unexpected split %+v", shares)
	}
}

func TestComputeSharesAmounts(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	if _, err := ComputeShares(SplitAmounts, 50, "EUR", []ShareInput{{a, 30}, {b, 10}}); err == nil {
		t.Fatal("expected an error when amounts do not add up to the total")
	}
	shares, err := ComputeShares(SplitAmounts, 50, "EUR", []ShareInput{{a, 30.5}, {b, 19.5}})
	if err != nil {
		t.Fatal(err)
	}
	if shares[0].Owed != 30.5 || shares[1].Owed != 19.5 {
		t.Fatalf("unexpected split %+v", shares)
	}
}

func TestComputeSharesRejectsDuplicates(t *testing.T) {
	a := uuid.New()
	if _, err := ComputeShares(SplitEqual, 10, "EUR", []ShareInput{{a, 1}, {a, 1}}); err == nil {
		t.Fatal("expected an error for a duplicated participant")
	}
}

func TestComputeBalances(t *testing.T) {
	alice, bob, carol := uuid.New(), uuid.New(), uuid.New()
	expenses := []Expense{
		// Alice pays 90 for everyone.
		{PaidBy: alice, Amount: 90, BaseAmount: 90, Shares: []Share{{alice, 1, 30}, {bob, 1, 30}, {carol, 1, 30}}},
		// Bob pays 3000 JPY (= 18 EUR) for Bob and Carol.
		{PaidBy: bob, Amount: 3000, BaseAmount: 18, Shares: []Share{{bob, 1, 1500}, {carol, 1, 1500}}},
	}
	got := ComputeBalances([]uuid.UUID{alice, bob, carol}, expenses, "EUR")

	want := map[uuid.UUID]float64{alice: 60, bob: -21, carol: -39}
	for _, b := range got.Balances {
		if b.Balance != want[b.ParticipantID] {
			t.Fatalf("balance of %s = %v, want %v", b.ParticipantID, b.Balance, want[b.ParticipantID])
		}
	}

	if len(got.Settlements) != 2 {
		t.Fatalf("expected 2 settlements, got %+v", got.Settlements)
	}
	received := 0.0
	for _, s := range got.Settlements {
		if s.To != alice {
			t.Fatalf("every settlement should go to alice: %+v", s)
		}
		received += s.Amount
	}
	if received != 60 {
		t.Fatalf("alice receives %v, want 60", received)
	}
}

func TestComputeBalancesSumToZero(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	expenses := []Expense{
		{PaidBy: a, Amount: 14, BaseAmount: 14, Shares: []Share{{a, 2, 7}, {b, 1, 3.5}, {c, 1, 3.5}}},
		// 3600 THB = 107.75 USD shared in three: 35.9166... each.
		{PaidBy: b, Amount: 3600, BaseAmount: 107.75, Shares: []Share{{a, 1, 1200}, {b, 1, 1200}, {c, 1, 1200}}},
	}
	got := ComputeBalances([]uuid.UUID{a, b, c}, expenses, "USD")

	sum := 0.0
	for _, bal := range got.Balances {
		sum += bal.Balance
	}
	if math.Abs(sum) > 1e-9 {
		t.Fatalf("balances sum to %v, want 0: %+v", sum, got.Balances)
	}
	for _, bal := range got.Balances {
		if bal.ParticipantID == a {
			for _, s := range got.Settlements {
				if s.From == a && s.Amount != -bal.Balance {
					t.Fatalf("settlement %v does not match balance %v", s.Amount, bal.Balance)
				}
			}
		}
	}
}

type fixedRates map[string]float64

func (f fixedRates) Get(_ context.Context, base, quote string, _ time.Time) (rates.Rate, error) {
	return rates.Rate{Base: base, Quote: quote, Rate: f[base+quote], Source: rates.SourceDaily, Date: "2026-10-20"}, nil
}

func testTrip() (trip.Trip, uuid.UUID, uuid.UUID) {
	a, b := uuid.New(), uuid.New()
	return trip.Trip{
		ID:           uuid.New(),
		Currency:     "EUR",
		AltCurrency:  "JPY",
		Participants: []trip.Participant{{ID: a}, {ID: b}},
	}, a, b
}

func ptr(v float64) *float64 { return &v }

func TestBuildConvertsWithFetchedRate(t *testing.T) {
	tr, a, b := testTrip()
	in := Input{Title: "Ramen", Date: "2026-10-20T20:15:00+09:00", PaidBy: a, Currency: "JPY", Amount: ptr(3000),
		AltCurrency: "EUR", Shares: []ShareInput{{a, 1}, {b, 1}}}

	e, err := Build(context.Background(), in, tr, fixedRates{"JPYEUR": 0.006})
	if err != nil {
		t.Fatal(err)
	}
	if e.AltCurrency != "EUR" || e.AltAmount != 18 || e.BaseAmount != 18 || e.RateSource != rates.SourceDaily {
		t.Fatalf("unexpected conversion %+v", e)
	}
	if e.Date != "2026-10-20T20:15:00+09:00" {
		t.Fatalf("date offset lost: %s", e.Date)
	}
}

func TestBuildDerivesManualRate(t *testing.T) {
	tr, a, b := testTrip()
	in := Input{Title: "Hotel", Date: "2026-10-20T10:00:00+09:00", PaidBy: a, Currency: "JPY", Amount: ptr(20000),
		AltCurrency: "EUR", AltAmount: ptr(125), Shares: []ShareInput{{a, 1}, {b, 1}}}

	e, err := Build(context.Background(), in, tr, fixedRates{})
	if err != nil {
		t.Fatal(err)
	}
	if e.RateSource != rates.SourceManual || e.Rate != 125.0/20000 || e.BaseAmount != 125 {
		t.Fatalf("unexpected manual rate %+v", e)
	}
}

func TestBuildFromAltAmountOnly(t *testing.T) {
	tr, a, b := testTrip()
	in := Input{Title: "Taxi", Date: "2026-10-20T10:00:00+09:00", PaidBy: a, Currency: "JPY", AltAmount: ptr(12),
		AltCurrency: "EUR", Shares: []ShareInput{{a, 1}, {b, 1}}}

	e, err := Build(context.Background(), in, tr, fixedRates{"JPYEUR": 0.006})
	if err != nil {
		t.Fatal(err)
	}
	if e.Amount != 2000 || e.AltAmount != 12 || e.BaseAmount != 12 {
		t.Fatalf("unexpected reverse conversion %+v", e)
	}
}

func TestBuildInTripCurrencyShowsSecondCurrency(t *testing.T) {
	tr, a, b := testTrip()
	in := Input{Title: "Train", Date: "2026-10-20T10:00:00+02:00", PaidBy: a, Amount: ptr(50),
		AltCurrency: "JPY", Shares: []ShareInput{{a, 1}, {b, 1}}}

	e, err := Build(context.Background(), in, tr, fixedRates{"EURJPY": 160})
	if err != nil {
		t.Fatal(err)
	}
	if e.Currency != "EUR" || e.AltCurrency != "JPY" || e.AltAmount != 8000 || e.BaseAmount != 50 {
		t.Fatalf("unexpected conversion %+v", e)
	}
}

func TestBuildThirdCurrency(t *testing.T) {
	tr, a, b := testTrip()
	in := Input{Title: "Duty free", Date: "2026-10-20T10:00:00+08:00", PaidBy: a, Currency: "USD", Amount: ptr(100),
		AltCurrency: "JPY", Shares: []ShareInput{{a, 1}, {b, 1}}}

	e, err := Build(context.Background(), in, tr, fixedRates{"USDJPY": 150, "USDEUR": 0.9})
	if err != nil {
		t.Fatal(err)
	}
	if e.AltAmount != 15000 || e.BaseAmount != 90 {
		t.Fatalf("unexpected conversion %+v", e)
	}
}

func TestBuildWithoutSecondCurrency(t *testing.T) {
	tr, a, b := testTrip()
	in := Input{Title: "Ramen", Date: "2026-10-20T20:15:00+09:00", PaidBy: a, Currency: "JPY", Amount: ptr(3000),
		Shares: []ShareInput{{a, 1}, {b, 1}}}

	e, err := Build(context.Background(), in, tr, fixedRates{"JPYEUR": 0.006})
	if err != nil {
		t.Fatal(err)
	}
	if e.AltCurrency != "" || e.AltAmount != 0 || e.RateSource != "" {
		t.Fatalf("no second currency was asked for: %+v", e)
	}
	if e.BaseAmount != 18 || e.BaseRate != 0.006 {
		t.Fatalf("the trip currency amount is still needed for balances: %+v", e)
	}
}

func TestBuildWithoutTime(t *testing.T) {
	tr, a, b := testTrip()
	in := Input{Title: "Museum", Date: "2026-10-20", PaidBy: a, Currency: "EUR", Amount: ptr(20),
		Shares: []ShareInput{{a, 1}, {b, 1}}}

	e, err := Build(context.Background(), in, tr, fixedRates{})
	if err != nil {
		t.Fatal(err)
	}
	if e.Date != "2026-10-20" {
		t.Fatalf("a date without time must stay a date: %q", e.Date)
	}

	in.Date = "20/10/2026"
	if _, err := Build(context.Background(), in, tr, fixedRates{}); err == nil {
		t.Fatal("expected an error for an invalid date")
	}
}

func TestParseDateOnlyUsesNoonOrNow(t *testing.T) {
	now := time.Date(2026, 10, 25, 18, 40, 0, 0, time.UTC)
	if _, at, _ := ParseDate("2026-10-20", now); !at.Equal(time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("past day should use noon, got %v", at)
	}
	if _, at, _ := ParseDate("2026-10-25", now); !at.Equal(now) {
		t.Fatalf("today should use now, got %v", at)
	}
}

func TestBuildMarksPersonalExpenses(t *testing.T) {
	tr, a, b := testTrip()
	in := Input{Title: "Souvenir", Date: "2026-10-20", PaidBy: a, Amount: ptr(15), Shares: []ShareInput{{a, 1}, {b, 0}}}
	e, err := Build(context.Background(), in, tr, fixedRates{})
	if err != nil {
		t.Fatal(err)
	}
	if !e.Personal {
		t.Fatal("an expense paid by its only beneficiary is personal")
	}

	in.Shares = []ShareInput{{b, 1}}
	if e, _ = Build(context.Background(), in, tr, fixedRates{}); e.Personal {
		t.Fatal("an expense paid for someone else is not personal")
	}
	in.Type, in.Shares = TypeTransfer, []ShareInput{{a, 1}}
	if e, _ = Build(context.Background(), in, tr, fixedRates{}); e.Personal {
		t.Fatal("a transfer is never personal")
	}
}

func TestVisibility(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	personal := Expense{PaidBy: a, Personal: true}
	shared := Expense{PaidBy: a}

	if !Shared.Visible(shared) || Shared.Visible(personal) {
		t.Fatal("shared listings hide personal expenses")
	}
	if !(Visibility{Viewer: a}).Visible(personal) {
		t.Fatal("the author sees their personal expense")
	}
	if (Visibility{Viewer: b}).Visible(personal) {
		t.Fatal("others do not see a personal expense")
	}

	c := uuid.New()
	dinner := Expense{PaidBy: a, Shares: []Share{{ParticipantID: a}, {ParticipantID: b}}}
	if !(Visibility{Viewer: b}).Visible(dinner) || (Visibility{Viewer: c}).Visible(dinner) {
		t.Fatal("an expense is seen by its payer and beneficiaries only")
	}
	if !Shared.Visible(dinner) {
		t.Fatal("shared listings hold every shared expense")
	}
}

func TestBuildPaymentMethod(t *testing.T) {
	tr, a, b := testTrip()
	in := Input{Title: "Taxi", Date: "2026-10-20", PaidBy: a, Amount: ptr(10), PaymentMethod: PaymentApplePay,
		Shares: []ShareInput{{a, 1}, {b, 1}}}
	e, err := Build(context.Background(), in, tr, fixedRates{})
	if err != nil {
		t.Fatal(err)
	}
	if e.PaymentMethod != PaymentApplePay {
		t.Fatalf("payment method lost: %q", e.PaymentMethod)
	}

	in.PaymentMethod = "cheque"
	if _, err := Build(context.Background(), in, tr, fixedRates{}); err == nil {
		t.Fatal("expected an error for an unknown payment method")
	}
}

func TestBalancesOfAnUnevenSplitStayExactToTheCent(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	shares, _ := ComputeShares(SplitEqual, 2.47, "EUR", []ShareInput{{a, 1}, {b, 1}})
	got := ComputeBalances([]uuid.UUID{a, b}, []Expense{{PaidBy: a, Amount: 2.47, BaseAmount: 2.47, Shares: shares}}, "EUR")

	sum := 0.0
	for _, bal := range got.Balances {
		sum += bal.Balance
		if math.Abs(bal.Paid-bal.Owed-bal.Balance) > 1e-9 {
			t.Fatalf("paid, share and balance disagree: %+v", bal)
		}
	}
	if math.Abs(sum) > 1e-9 {
		t.Fatalf("balances sum to %v, want 0: %+v", sum, got.Balances)
	}
	if len(got.Settlements) != 1 || got.Settlements[0].From != b || got.Settlements[0].To != a {
		t.Fatalf("expected one payment from b to a: %+v", got.Settlements)
	}
	if amount := got.Settlements[0].Amount; amount != 1.23 && amount != 1.24 {
		t.Fatalf("b owes half of 2.47, got %v", amount)
	}

	// Three people sharing 10: balances still add up to zero to the cent.
	c := uuid.New()
	shares, _ = ComputeShares(SplitEqual, 10, "EUR", []ShareInput{{a, 1}, {b, 1}, {c, 1}})
	got = ComputeBalances([]uuid.UUID{a, b, c}, []Expense{{PaidBy: a, Amount: 10, BaseAmount: 10, Shares: shares}}, "EUR")
	sum = 0
	for _, bal := range got.Balances {
		sum += bal.Balance
	}
	received := 0.0
	for _, st := range got.Settlements {
		received += st.Amount
	}
	if math.Abs(sum) > 1e-9 || math.Abs(received-got.Balances[0].Balance) > 1e-9 {
		t.Fatalf("balances %+v and settlements %+v do not match", got.Balances, got.Settlements)
	}
}
