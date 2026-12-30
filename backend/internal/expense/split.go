package expense

import (
	"errors"
	"fmt"
	"math"

	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/google/uuid"
)

// ComputeShares divides total (in currency) between participants according to the split mode.
//
// Shares are kept exact (2.47 for two gives 1.235 each): an equal split stays
// equal. Rounding to the cent happens once, on balances (see ComputeBalances).
// With the amounts mode, the amounts typed are kept as they are.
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
		if s.Value > money.MaxAmount {
			return nil, money.ErrTooLarge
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
		return distribute(selected, float64(len(selected)), total), nil

	case SplitShares:
		return distribute(selected, sum, total), nil

	case SplitPercent:
		if math.Abs(sum-100) > 0.01 {
			return nil, fmt.Errorf("percentages must add up to 100 (got %.2f)", sum)
		}
		return distribute(selected, sum, total), nil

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

// distribute splits total proportionally to the share values (weights), exactly.
func distribute(selected []ShareInput, weightSum, total float64) []Share {
	shares := make([]Share, len(selected))
	for i, s := range selected {
		shares[i] = Share{
			ParticipantID: s.ParticipantID,
			Value:         s.Value,
			Owed:          money.RoundTo(total*s.Value/weightSum, sharePrecision),
		}
	}
	return shares
}

// sharePrecision is the number of decimals kept on exact shares.
const sharePrecision = 6
