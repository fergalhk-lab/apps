// billsplit/internal/domain/splits_test.go
package domain_test

import (
	"math"
	"testing"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/stretchr/testify/require"
)

func TestValidateSplits_Valid(t *testing.T) {
	err := domain.ValidateSplits(gbp(10000), map[string]money.Money{"alice": gbp(3000), "bob": gbp(7000)}, []string{"alice", "bob"})
	require.NoError(t, err)
}

func TestValidateSplits_DoesNotSum(t *testing.T) {
	err := domain.ValidateSplits(gbp(10000), map[string]money.Money{"alice": gbp(3000), "bob": gbp(6000)}, []string{"alice", "bob"})
	require.EqualError(t, err, "splits sum GBP 90.00 does not equal total GBP 100.00")
}

func TestValidateSplits_UnknownMember(t *testing.T) {
	err := domain.ValidateSplits(gbp(10000), map[string]money.Money{"alice": gbp(5000), "carol": gbp(5000)}, []string{"alice", "bob"})
	require.Error(t, err, "expected error: unknown member in splits")
}

func TestValidateSplits_NegativeAmount(t *testing.T) {
	err := domain.ValidateSplits(gbp(10000), map[string]money.Money{"alice": gbp(11000), "bob": gbp(-1000)}, []string{"alice", "bob"})
	require.Error(t, err, "expected error: negative split")
}

func TestValidateSplits_Empty(t *testing.T) {
	err := domain.ValidateSplits(gbp(10000), map[string]money.Money{}, []string{"alice", "bob"})
	require.Error(t, err, "expected error: empty splits")
}

func TestValidateSplits_MustSumExactly(t *testing.T) {
	members := []string{"alice", "bob"}
	require.NoError(t, domain.ValidateSplits(gbp(1001), map[string]money.Money{"alice": gbp(501), "bob": gbp(500)}, members))
	require.Error(t, domain.ValidateSplits(gbp(1001), map[string]money.Money{"alice": gbp(500), "bob": gbp(500)}, members))
}

func TestValidateSplits_SplitCurrencyMismatch(t *testing.T) {
	err := domain.ValidateSplits(gbp(100), map[string]money.Money{"alice": money.New(100, "EUR")}, []string{"alice"})
	require.ErrorIs(t, err, money.ErrCurrencyMismatch)
}

func TestValidateSplits_TotalMustBePositive(t *testing.T) {
	require.Error(t, domain.ValidateSplits(gbp(0), map[string]money.Money{"alice": gbp(0)}, []string{"alice"}))
	require.Error(t, domain.ValidateSplits(gbp(-100), map[string]money.Money{"alice": gbp(-100)}, []string{"alice"}))
}

// These splits wrap int64 round to exactly the total if they are summed
// without a bound.
func TestValidateSplits_OverflowingSumRejected(t *testing.T) {
	err := domain.ValidateSplits(gbp(100), map[string]money.Money{
		"alice": gbp(math.MaxInt64), "bob": gbp(math.MaxInt64), "carol": gbp(102),
	}, []string{"alice", "bob", "carol"})
	require.EqualError(t, err, "splits exceed total GBP 1.00")
}
