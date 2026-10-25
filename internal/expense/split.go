package expense

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/google/uuid"
)

// ComputeShares divides total (in currency) between participants according to the split mode.
//
// Owed amounts are rounded to the currency precision and always add up to the
// total exactly: the leftover units go to the largest rounding remainders.
func ComputeShares(mode SplitMode, total float64, currency string, inputs []ShareInput) ([]Share, error) {
	seen := map[uuid.UUID]bool{}
	selected := make([]ShareInput, 0, len(inputs))
	for _, s := range inputs {
		if seen[s.ParticipantID] {
			return nil, errors.New("a participant appears twice in shares")
		}
		seen[s.ParticipantID] = true
		if s.Value < 0 {
			return nil, errors.New("share values must be positive")
		}
		if s.Value > 0 {
			selected = append(selected, s)
		}
	}
	if len(selected) == 0 {
		return nil, errors.New("at least one participant must share the expense")
	}

	unit := money.Unit(currency)
	sum := 0.0
	for _, s := range selected {
		sum += s.Value
	}

	switch mode {
	case SplitEqual:
		for i := range selected {
			selected[i].Value = 1
		}
		return distribute(selected, float64(len(selected)), total, currency), nil

	case SplitShares:
		return distribute(selected, sum, total, currency), nil

	case SplitPercent:
		if math.Abs(sum-100) > 0.01 {
			return nil, fmt.Errorf("percentages must add up to 100 (got %.2f)", sum)
		}
		return distribute(selected, sum, total, currency), nil

	case SplitAmounts:
		if math.Abs(sum-total) > unit/2 {
			return nil, fmt.Errorf("amounts must add up to %.*f (got %.*f)", money.Decimals(currency), total, money.Decimals(currency), sum)
		}
		shares := make([]Share, len(selected))
		for i, s := range selected {
			shares[i] = Share{ParticipantID: s.ParticipantID, Value: s.Value, Owed: money.Round(s.Value, currency)}
		}
		return shares, nil

	default:
		return nil, fmt.Errorf("unknown split mode %q", mode)
	}
}

// distribute splits total proportionally to the share values (weights) with the
// largest remainder method, in units of the currency.
func distribute(selected []ShareInput, weightSum, total float64, currency string) []Share {
	unit := money.Unit(currency)
	totalUnits := int64(math.Round(total / unit))

	type part struct {
		index     int
		units     int64
		remainder float64
	}
	parts := make([]part, len(selected))
	var assigned int64
	for i, s := range selected {
		exact := float64(totalUnits) * s.Value / weightSum
		floor := math.Floor(exact + 1e-9)
		parts[i] = part{index: i, units: int64(floor), remainder: exact - floor}
		assigned += int64(floor)
	}

	order := make([]int, len(parts))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return parts[order[a]].remainder > parts[order[b]].remainder })
	for k := int64(0); k < totalUnits-assigned; k++ {
		parts[order[int(k)%len(order)]].units++
	}

	shares := make([]Share, len(selected))
	for i, s := range selected {
		shares[i] = Share{
			ParticipantID: s.ParticipantID,
			Value:         s.Value,
			Owed:          money.Round(float64(parts[i].units)*unit, currency),
		}
	}
	return shares
}
