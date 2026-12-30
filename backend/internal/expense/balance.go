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
		// Shares are in the expense currency: they are converted exactly, in
		// proportion of the base amount. Rounding only happens on balances.
		sum := 0.0
		for _, s := range e.Shares {
			sum += s.Owed
		}
		if sum <= 0 {
			continue
		}
		for _, s := range e.Shares {
			owed[s.ParticipantID] += s.Owed * e.BaseAmount / sum
		}
	}

	result := Balances{Currency: currency, Balances: []Balance{}, Settlements: []Settlement{}}
	type pending struct {
		id    uuid.UUID
		units int64
	}
	var creditors, debtors []pending

	exact := make([]float64, len(participants))
	for i, id := range participants {
		exact[i] = paid[id] - owed[id]
	}
	rounded := roundToZeroSum(exact, unit)

	for i, id := range participants {
		units := rounded[i]
		b := Balance{
			ParticipantID: id,
			Paid:          money.Round(paid[id], currency),
			Balance:       money.Round(float64(units)*unit, currency),
		}
		// The share shown is what makes paid and balance consistent to the cent.
		b.Owed = money.Round(b.Paid-b.Balance, currency)
		result.Balances = append(result.Balances, b)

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

// roundToZeroSum rounds amounts (which add up to zero) to whole units so that
// the rounded values still add up to zero exactly: everything is rounded down,
// then the missing units go to the largest remainders. The cent that an even
// split cannot share is thus never pinned on the same person.
func roundToZeroSum(values []float64, unit float64) []int64 {
	type part struct {
		index     int
		remainder float64
	}
	rounded := make([]int64, len(values))
	parts := make([]part, len(values))
	var sum int64
	total := 0.0
	for i, v := range values {
		x := v / unit
		floor := math.Floor(x + 1e-9)
		rounded[i] = int64(floor)
		parts[i] = part{i, x - floor}
		sum += rounded[i]
		total += x
	}
	missing := int64(math.Round(total)) - sum
	sort.SliceStable(parts, func(a, b int) bool { return parts[a].remainder > parts[b].remainder })
	for k := int64(0); k < missing && int(k) < len(parts); k++ {
		rounded[parts[k].index]++
	}
	return rounded
}
