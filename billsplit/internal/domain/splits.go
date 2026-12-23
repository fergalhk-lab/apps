// billsplit/internal/domain/splits.go
package domain

import (
	"fmt"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
)

// ValidateSplits checks that splits are valid: total is positive, all keys are
// group members, no values are negative, every value is in the currency of
// total, and the sum equals total.
func ValidateSplits(total money.Money, splits map[string]money.Money, members []string) error {
	if total.Amount <= 0 {
		return fmt.Errorf("total must be positive")
	}
	if len(splits) == 0 {
		return fmt.Errorf("splits must not be empty")
	}

	memberSet := make(map[string]struct{}, len(members))
	for _, m := range members {
		memberSet[m] = struct{}{}
	}

	sum := money.New(0, total.Currency)
	for user, amount := range splits {
		if _, ok := memberSet[user]; !ok {
			return fmt.Errorf("unknown member %q in splits", user)
		}
		if amount.Amount < 0 {
			return fmt.Errorf("split for %q must not be negative", user)
		}
		next, err := sum.Add(amount)
		if err != nil {
			return fmt.Errorf("split for %q: %w", user, err)
		}
		// Bounding sum by total also stops it wrapping around.
		if amount.Amount > total.Amount-sum.Amount {
			return fmt.Errorf("splits exceed total %s", total)
		}
		sum = next
	}

	if sum != total {
		return fmt.Errorf("splits sum %s does not equal total %s", sum, total)
	}
	return nil
}
