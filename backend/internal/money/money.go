package money

import (
	"errors"
	"math"
	"strings"
)

// MaxAmount bounds the amounts typed: beyond, their sums and conversions could
// leave what a float64, and so JSON, can hold.
const MaxAmount = 1e12

// ErrTooLarge is returned for an amount above MaxAmount.
var ErrTooLarge = errors.New("the amount is too large")

// zeroDecimal lists the ISO 4217 currencies that have no minor unit in practice.
var zeroDecimal = map[string]bool{
	"BIF": true, "CLP": true, "DJF": true, "GNF": true, "ISK": true, "JPY": true,
	"KMF": true, "KRW": true, "PYG": true, "RWF": true, "UGX": true, "VND": true,
	"VUV": true, "XAF": true, "XOF": true, "XPF": true,
}

// Decimals returns the number of decimals used to display and round a currency.
func Decimals(currency string) int {
	if zeroDecimal[strings.ToUpper(currency)] {
		return 0
	}
	return 2
}

// Round rounds an amount to the precision of its currency.
func Round(amount float64, currency string) float64 {
	return RoundTo(amount, Decimals(currency))
}

// RoundTo rounds an amount half away from zero to the given number of decimals.
func RoundTo(amount float64, decimals int) float64 {
	p := math.Pow10(decimals)
	return math.Round(amount*p) / p
}

// Unit returns the smallest representable amount of a currency (0.01, 1, ...).
func Unit(currency string) float64 {
	return math.Pow10(-Decimals(currency))
}

// Normalize upper-cases and trims a currency code.
func Normalize(currency string) string {
	return strings.ToUpper(strings.TrimSpace(currency))
}

// Valid reports whether a currency code looks like an ISO 4217 code.
func Valid(currency string) bool {
	if len(currency) != 3 {
		return false
	}
	for _, c := range currency {
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}
