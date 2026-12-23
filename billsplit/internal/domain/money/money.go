// Package money represents monetary amounts as integer minor units.
package money

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// ErrCurrencyMismatch is returned when combining amounts of different currencies.
var ErrCurrencyMismatch = errors.New("currency mismatch")

// maxExact is the largest magnitude at which float64 holds every integer exactly.
const maxExact = 1 << 53

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

// Money is an amount in the minor units of a currency.
type Money struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

// New returns amount minor units of currency.
func New(amount int64, currency string) Money {
	return Money{Amount: amount, Currency: currency}
}

// Exponent returns the number of ISO 4217 minor-unit digits for currency.
func Exponent(currency string) int {
	switch currency {
	case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	default:
		return 2
	}
}

// ValidCurrency reports whether code is three upper-case letters.
func ValidCurrency(code string) bool {
	return currencyPattern.MatchString(code)
}

// Validate checks that the currency is three upper-case letters and that JSON
// clients can represent the amount exactly.
func (m Money) Validate() error {
	if !ValidCurrency(m.Currency) {
		return fmt.Errorf("invalid currency code %q", m.Currency)
	}
	if m.Amount > maxExact || m.Amount < -maxExact {
		return fmt.Errorf("amount out of range: %d", m.Amount)
	}
	return nil
}

// Add returns m + o. Both must share a currency.
func (m Money) Add(o Money) (Money, error) {
	if m.Currency != o.Currency {
		return Money{}, fmt.Errorf("add %s to %s: %w", o.Currency, m.Currency, ErrCurrencyMismatch)
	}
	return New(m.Amount+o.Amount, m.Currency), nil
}

// Sub returns m - o. Both must share a currency.
func (m Money) Sub(o Money) (Money, error) {
	if m.Currency != o.Currency {
		return Money{}, fmt.Errorf("subtract %s from %s: %w", o.Currency, m.Currency, ErrCurrencyMismatch)
	}
	return New(m.Amount-o.Amount, m.Currency), nil
}

// Float returns the amount in major units.
func (m Money) Float() float64 {
	return float64(m.Amount) / math.Pow10(Exponent(m.Currency))
}

// String formats the amount as currency code and major units, e.g. "GBP 12.50".
func (m Money) String() string {
	exp := Exponent(m.Currency)
	digits := strconv.FormatInt(m.Amount, 10)
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "-", digits[1:]
	}
	if exp > 0 {
		if len(digits) <= exp {
			digits = strings.Repeat("0", exp+1-len(digits)) + digits
		}
		digits = digits[:len(digits)-exp] + "." + digits[len(digits)-exp:]
	}
	return m.Currency + " " + sign + digits
}

// FromFloat converts an amount in major units, rounding half away from zero
// to the minor unit of currency.
func FromFloat(major float64, currency string) (Money, error) {
	minor := math.Round(major * math.Pow10(Exponent(currency)))
	if math.IsNaN(minor) || math.Abs(minor) > maxExact {
		return Money{}, fmt.Errorf("amount %v %s is not finite or out of range", major, currency)
	}
	return New(int64(minor), currency), nil
}

// Allocate splits a non-negative total in proportion to weights using the
// largest-remainder method, so the parts always sum to total. Ties go to the
// lowest index.
func Allocate(total Money, weights []float64) ([]Money, error) {
	if total.Amount < 0 {
		return nil, fmt.Errorf("cannot allocate negative total %s", total)
	}
	if slices.ContainsFunc(weights, func(w float64) bool { return w < 0 || math.IsNaN(w) || math.IsInf(w, 0) }) {
		return nil, fmt.Errorf("weights must be finite and non-negative: %v", weights)
	}
	var sum float64
	for _, w := range weights {
		sum += w
	}
	if sum <= 0 || math.IsInf(sum, 0) {
		return nil, fmt.Errorf("weights must have a positive, finite sum: %v", weights)
	}

	parts := make([]Money, len(weights))
	key := make([]float64, len(weights))
	order := make([]int, len(weights))
	leftover := total.Amount
	for i, w := range weights {
		raw := float64(total.Amount) * w / sum
		base := math.Floor(raw)
		parts[i] = New(int64(base), total.Currency)
		// Quantised so equal fractions tie despite differing float error.
		key[i] = math.Round((raw - base) * 1e6)
		order[i] = i
		leftover -= parts[i].Amount
	}
	if leftover < 0 || leftover > int64(len(weights)) {
		return nil, fmt.Errorf("cannot allocate %s exactly across weights %v", total, weights)
	}
	sort.SliceStable(order, func(a, b int) bool { return key[order[a]] > key[order[b]] })
	for _, i := range order[:leftover] {
		parts[i].Amount++
	}
	return parts, nil
}
