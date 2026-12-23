// billsplit/internal/domain/balance_test.go
package domain_test

import (
	"testing"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func gbp(n int64) money.Money { return money.New(n, "GBP") }

func gbpGroup(members []string, events ...domain.Event) domain.Group {
	return domain.Group{Members: members, Currency: "GBP", Events: events}
}

// dinner is a GBP 100.00 expense paid by alice and split evenly with bob.
func dinner() domain.Event {
	return domain.Event{ID: "e1", Type: domain.EventTypeExpense, PaidBy: "alice", Amount: gbp(10000),
		Splits: map[string]money.Money{"alice": gbp(5000), "bob": gbp(5000)}}
}

func repayment() domain.Event {
	return domain.Event{ID: "e2", Type: domain.EventTypeSettlement, From: "bob", To: "alice", Amount: gbp(5000)}
}

func reversal() domain.Event {
	return domain.Event{ID: "e2", Type: domain.EventTypeReversal, ReversedEventID: "e1"}
}

func computeBalances(t *testing.T, g domain.Group) map[string]money.Money {
	t.Helper()
	b, err := domain.ComputeBalances(g)
	require.NoError(t, err)
	return b
}

func TestComputeBalances_SimpleExpense(t *testing.T) {
	got := computeBalances(t, gbpGroup([]string{"alice", "bob"}, dinner()))
	assert.Equal(t, map[string]money.Money{"alice": gbp(5000), "bob": gbp(-5000)}, got)
}

func TestComputeBalances_UnequalSplits(t *testing.T) {
	got := computeBalances(t, gbpGroup([]string{"alice", "bob", "carol"}, domain.Event{
		ID: "e1", Type: domain.EventTypeExpense, PaidBy: "alice", Amount: gbp(6000),
		Splits: map[string]money.Money{"alice": gbp(1000), "bob": gbp(2500), "carol": gbp(2500)},
	}))
	assert.Equal(t, map[string]money.Money{"alice": gbp(5000), "bob": gbp(-2500), "carol": gbp(-2500)}, got)
}

func TestComputeBalances_Settlement(t *testing.T) {
	got := computeBalances(t, gbpGroup([]string{"alice", "bob"}, dinner(), repayment()))
	assert.Equal(t, map[string]money.Money{"alice": gbp(0), "bob": gbp(0)}, got)
}

func TestComputeBalances_Reversal(t *testing.T) {
	got := computeBalances(t, gbpGroup([]string{"alice", "bob"}, dinner(), reversal()))
	assert.Equal(t, map[string]money.Money{"alice": gbp(0), "bob": gbp(0)}, got)
}

// The payer of an expense is not checked against the member list, so replay
// must cope with a name it has not seen.
func TestComputeBalances_PayerOutsideMemberList(t *testing.T) {
	got := computeBalances(t, gbpGroup([]string{"bob"}, domain.Event{
		ID: "e1", Type: domain.EventTypeExpense, PaidBy: "mallory", Amount: gbp(100),
		Splits: map[string]money.Money{"bob": gbp(100)},
	}))
	assert.Equal(t, map[string]money.Money{"mallory": gbp(100), "bob": gbp(-100)}, got)
}

func TestComputeBalances_UsesGroupCurrencyForEveryMember(t *testing.T) {
	g := domain.Group{Members: []string{"alice", "bob"}, Currency: "JPY"}
	got, err := domain.ComputeBalances(g)
	require.NoError(t, err)
	assert.Equal(t, map[string]money.Money{"alice": money.New(0, "JPY"), "bob": money.New(0, "JPY")}, got)
}

func TestComputeBalances_CurrencyMismatch(t *testing.T) {
	g := domain.Group{Members: []string{"alice", "bob"}, Currency: "GBP", Events: []domain.Event{{
		ID: "e1", Type: domain.EventTypeExpense, PaidBy: "alice", Amount: money.New(100, "EUR"),
		Splits: map[string]money.Money{"bob": money.New(100, "EUR")},
	}}}
	_, err := domain.ComputeBalances(g)
	require.ErrorIs(t, err, money.ErrCurrencyMismatch)
}

// --- ComputeSettlements tests ---

func TestComputeSettlements_Simple(t *testing.T) {
	got := domain.ComputeSettlements(map[string]money.Money{"alice": gbp(5000), "bob": gbp(-5000)})
	assert.Equal(t, []domain.Settlement{{From: "bob", To: "alice", Amount: gbp(5000)}}, got)
}

func TestComputeSettlements_ThreePeopleOneCreditor(t *testing.T) {
	// bob < carol alphabetically, so bob appears first
	got := domain.ComputeSettlements(map[string]money.Money{"alice": gbp(5000), "bob": gbp(-2500), "carol": gbp(-2500)})
	assert.Equal(t, []domain.Settlement{
		{From: "bob", To: "alice", Amount: gbp(2500)},
		{From: "carol", To: "alice", Amount: gbp(2500)},
	}, got)
}

func TestComputeSettlements_Balanced(t *testing.T) {
	got := domain.ComputeSettlements(map[string]money.Money{"alice": gbp(0), "bob": gbp(0)})
	assert.Empty(t, got)
}

func TestComputeSettlements_AllZero(t *testing.T) {
	got := domain.ComputeSettlements(map[string]money.Money{"alice": gbp(0), "bob": gbp(0), "carol": gbp(0)})
	assert.Empty(t, got)
}

func TestComputeSettlements_SinglePerson(t *testing.T) {
	got := domain.ComputeSettlements(map[string]money.Money{"alice": gbp(0)})
	assert.Empty(t, got)
}

func TestComputeSettlements_Consolidates(t *testing.T) {
	// carol < dave (debtors sorted alpha); alice < bob (creditors sorted alpha)
	got := domain.ComputeSettlements(map[string]money.Money{
		"alice": gbp(3000), "bob": gbp(3000), "carol": gbp(-3000), "dave": gbp(-3000),
	})
	assert.Equal(t, []domain.Settlement{
		{From: "carol", To: "alice", Amount: gbp(3000)},
		{From: "dave", To: "bob", Amount: gbp(3000)},
	}, got)
}

func TestComputeSettlements_UnevenMatch(t *testing.T) {
	got := domain.ComputeSettlements(map[string]money.Money{"alice": gbp(10000), "bob": gbp(-6000), "carol": gbp(-4000)})
	assert.Equal(t, []domain.Settlement{
		{From: "bob", To: "alice", Amount: gbp(6000)},
		{From: "carol", To: "alice", Amount: gbp(4000)},
	}, got)
}

func TestComputeSettlements_ChainedDebts(t *testing.T) {
	// alice owes bob, bob owes carol: bob nets to zero and drops out
	got := domain.ComputeSettlements(map[string]money.Money{"alice": gbp(-1000), "bob": gbp(0), "carol": gbp(1000)})
	assert.Equal(t, []domain.Settlement{{From: "alice", To: "carol", Amount: gbp(1000)}}, got)
}

func TestComputeSettlements_FractionalAmounts(t *testing.T) {
	got := domain.ComputeSettlements(map[string]money.Money{"alice": gbp(3334), "bob": gbp(-1667), "carol": gbp(-1667)})
	assert.Equal(t, []domain.Settlement{
		{From: "bob", To: "alice", Amount: gbp(1667)},
		{From: "carol", To: "alice", Amount: gbp(1667)},
	}, got)
}

func TestComputeSettlements_ExactMinorUnits(t *testing.T) {
	got := domain.ComputeSettlements(map[string]money.Money{"alice": gbp(1001), "bob": gbp(-334), "carol": gbp(-667)})
	assert.Equal(t, []domain.Settlement{
		{From: "bob", To: "alice", Amount: gbp(334)},
		{From: "carol", To: "alice", Amount: gbp(667)},
	}, got)
}

func TestComputeSettlements_SumsToZeroInvariant(t *testing.T) {
	// Property: sum of all settlement amounts must equal sum of all positive balances
	got := domain.ComputeSettlements(map[string]money.Money{
		"alice": gbp(12000), "bob": gbp(-3000), "carol": gbp(-5000), "dave": gbp(-4000),
	})

	var total int64
	for _, s := range got {
		total += s.Amount.Amount
	}
	assert.Equal(t, int64(12000), total)
}

func TestComputeSettlements_NoNegativeAmounts(t *testing.T) {
	got := domain.ComputeSettlements(map[string]money.Money{"alice": gbp(7500), "bob": gbp(-2500), "carol": gbp(-5000)})
	require.NotEmpty(t, got)
	for _, s := range got {
		assert.Positive(t, s.Amount.Amount, "settlement %+v", s)
	}
}

func TestComputeSettlements_FromAndToAreDifferent(t *testing.T) {
	got := domain.ComputeSettlements(map[string]money.Money{"alice": gbp(5000), "bob": gbp(-5000)})
	require.NotEmpty(t, got)
	for _, s := range got {
		assert.NotEqual(t, s.From, s.To, "settlement %+v", s)
	}
}

func TestComputeSettlements_AfterFullSettlementEventIsEmpty(t *testing.T) {
	balances := computeBalances(t, gbpGroup([]string{"alice", "bob"}, dinner(), repayment()))
	assert.Empty(t, domain.ComputeSettlements(balances))
}

func TestComputeSettlements_AfterReversalEventIsEmpty(t *testing.T) {
	balances := computeBalances(t, gbpGroup([]string{"alice", "bob"}, dinner(), reversal()))
	assert.Empty(t, domain.ComputeSettlements(balances))
}

func TestComputeSettlements_LargeGroup(t *testing.T) {
	got := domain.ComputeSettlements(map[string]money.Money{
		"alice": gbp(8000), "bob": gbp(-2000), "carol": gbp(-2000), "dave": gbp(-2000), "eve": gbp(-2000),
	})
	assert.Equal(t, []domain.Settlement{
		{From: "bob", To: "alice", Amount: gbp(2000)},
		{From: "carol", To: "alice", Amount: gbp(2000)},
		{From: "dave", To: "alice", Amount: gbp(2000)},
		{From: "eve", To: "alice", Amount: gbp(2000)},
	}, got)
}
