package expense

import (
	"math"
	"sort"

	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/google/uuid"
)

// Balance sums up what a participant paid and consumed, in the trip currency.
type Balance struct {
	ParticipantID uuid.UUID `json:"participantId"`
	Paid          float64   `json:"paid"`
	Owed          float64   `json:"owed"`
	// Balance is positive when the participant must receive money.
	Balance float64 `json:"balance"`
}

// Settlement is a payment that brings balances back to zero.
type Settlement struct {
	From   uuid.UUID `json:"from"`
	To     uuid.UUID `json:"to"`
	Amount float64   `json:"amount"`
}

// Balances is the result of ComputeBalances.
type Balances struct {
	Currency    string       `json:"currency"`
	Balances    []Balance    `json:"balances"`
	Settlements []Settlement `json:"settlements"`
}

// ComputeBalances computes the balance of every participant and the minimal
// set of payments (greedy, largest debtor to largest creditor) to settle them.
func ComputeBalances(participants []uuid.UUID, expenses []Expense, currency string) Balances {
	unit := money.Unit(currency)
	paid := map[uuid.UUID]float64{}
	owed := map[uuid.UUID]float64{}

	for _, e := range expenses {
		paid[e.PaidBy] += e.BaseAmount
		if e.Amount == 0 || len(e.Shares) == 0 {
			continue
		}
		// Shares are in the expense currency: allocate the base amount in
		// proportion to them, to the cent, so that they add up to it exactly
		// and balances always sum to zero.
		weights := make([]ShareInput, len(e.Shares))
		sum := 0.0
		for i, s := range e.Shares {
			weights[i] = ShareInput{ParticipantID: s.ParticipantID, Value: s.Owed}
			sum += s.Owed
		}
		if sum <= 0 {
			continue
		}
		for _, s := range distribute(weights, sum, e.BaseAmount, currency) {
			owed[s.ParticipantID] += s.Owed
		}
	}

	result := Balances{Currency: currency, Balances: []Balance{}, Settlements: []Settlement{}}
	type pending struct {
		id    uuid.UUID
		units int64
	}
	var creditors, debtors []pending

	for _, id := range participants {
		b := Balance{
			ParticipantID: id,
			Paid:          money.Round(paid[id], currency),
			Owed:          money.Round(owed[id], currency),
		}
		b.Balance = money.Round(paid[id]-owed[id], currency)
		result.Balances = append(result.Balances, b)

		units := int64(math.Round((paid[id] - owed[id]) / unit))
		switch {
		case units > 0:
			creditors = append(creditors, pending{id, units})
		case units < 0:
			debtors = append(debtors, pending{id, -units})
		}
	}

	for len(creditors) > 0 && len(debtors) > 0 {
		sort.SliceStable(creditors, func(i, j int) bool { return creditors[i].units > creditors[j].units })
		sort.SliceStable(debtors, func(i, j int) bool { return debtors[i].units > debtors[j].units })

		c, d := &creditors[0], &debtors[0]
		amount := min(c.units, d.units)
		result.Settlements = append(result.Settlements, Settlement{
			From:   d.id,
			To:     c.id,
			Amount: money.Round(float64(amount)*unit, currency),
		})
		c.units -= amount
		d.units -= amount
		if c.units == 0 {
			creditors = creditors[1:]
		}
		if d.units == 0 {
			debtors = debtors[1:]
		}
	}

	return result
}
