// billsplit/internal/service/expenses_test.go
package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	localstore "github.com/fergalhk-lab/apps/billsplit/internal/store"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

func setupExpenseTest(t *testing.T) (*service.AuthService, *service.InviteService, *service.GroupService, *service.ExpenseService) {
	t.Helper()
	auth, invites, groups, expenses, _ := setupExpenseTestWithStore(t)
	return auth, invites, groups, expenses
}

// setupExpenseTestWithStore also returns the store backing the services.
func setupExpenseTestWithStore(t *testing.T) (*service.AuthService, *service.InviteService, *service.GroupService, *service.ExpenseService, localstore.Store) {
	t.Helper()
	st := newTestStore(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	expenses := service.NewExpenseService(st, testDedupLookback, zaptest.NewLogger(t))
	return auth, invites, groups, expenses, st
}

func eur(n int64) money.Money { return money.New(n, "EUR") }

func registerAndCreateGroup(t *testing.T, auth *service.AuthService, invites *service.InviteService, groups *service.GroupService) (groupID, aliceID, bobID string) {
	t.Helper()
	return registerAndCreateGroupIn(t, auth, invites, groups, "EUR")
}

// registerAndCreateGroupIn registers alice and bob and creates a group for them
// with the given base currency.
func registerAndCreateGroupIn(t *testing.T, auth *service.AuthService, invites *service.InviteService, groups *service.GroupService, currency string) (groupID, aliceID, bobID string) {
	t.Helper()
	ctx := context.Background()

	codeA, err := invites.GenerateInvite(ctx, false)
	require.NoError(t, err, "generate invite alice: %v", err)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", codeA)
	require.NoError(t, err, "register alice: %v", err)

	codeB, err := invites.GenerateInvite(ctx, false)
	require.NoError(t, err, "generate invite bob: %v", err)
	bob, err := auth.RegisterWithGoogle(ctx, "bob", "bob", codeB)
	require.NoError(t, err, "register bob: %v", err)

	aliceID, bobID = alice.Claims.UserID, bob.Claims.UserID
	groupID, err = groups.CreateGroup(ctx, aliceID, "Trip", currency, []string{bobID})
	require.NoError(t, err, "create group: %v", err)
	return groupID, aliceID, bobID
}

func TestAddExpense(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	eventID, err := expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(10000), map[string]money.Money{
		aliceID: eur(5000),
		bobID:   eur(5000),
	}, nil)
	require.NoError(t, err, "add expense: %v", err)
	require.NotEmpty(t, eventID, "expected non-empty event ID")
}

func TestAddExpense_InvalidSplits(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	_, err := expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(10000), map[string]money.Money{
		aliceID: eur(4000),
		bobID:   eur(4000),
	}, nil)
	require.Error(t, err, "expected error for invalid splits")
}

func TestAddExpense_UnknownMemberInSplits(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, _ := registerAndCreateGroup(t, auth, invites, groups)

	_, err := expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(10000), map[string]money.Money{
		aliceID:  eur(5000),
		"nobody": eur(5000),
	}, nil)
	require.Error(t, err, "expected error for unknown split member")
}

func TestCancelExpense(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	eventID, err := expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(10000), map[string]money.Money{
		aliceID: eur(5000),
		bobID:   eur(5000),
	}, nil)
	require.NoError(t, err, "add expense: %v", err)

	err = expenses.CancelExpense(ctx, groupID, aliceID, eventID)
	require.NoError(t, err, "cancel expense: %v", err)
}

func TestCancelExpense_AlreadyCancelled(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	eventID, _ := expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(10000), map[string]money.Money{
		aliceID: eur(5000),
		bobID:   eur(5000),
	}, nil)
	_ = expenses.CancelExpense(ctx, groupID, aliceID, eventID)

	err := expenses.CancelExpense(ctx, groupID, aliceID, eventID)
	require.Error(t, err, "expected error cancelling already-cancelled expense")
}

func TestCancelExpense_NotFound(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, _ := registerAndCreateGroup(t, auth, invites, groups)

	err := expenses.CancelExpense(ctx, groupID, aliceID, "nonexistent-id")
	require.ErrorIs(t, err, service.ErrEventNotFound)
}

func TestCancelExpense_NotCreator(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	eventID, err := expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(10000), map[string]money.Money{
		aliceID: eur(5000),
		bobID:   eur(5000),
	}, nil)
	require.NoError(t, err)

	err = expenses.CancelExpense(ctx, groupID, bobID, eventID)
	require.ErrorIs(t, err, service.ErrNotExpenseCreator)

	events, total, err := expenses.ListEvents(ctx, groupID, 10, 0, true)
	require.NoError(t, err)
	require.Equal(t, 1, total, "a rejected cancel must not append a reversal")
	assert.Equal(t, domain.EventTypeExpense, events[0].Type)
}

func TestCancelExpense_NotCreatorAfterCancelled(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	eventID, err := expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(10000), map[string]money.Money{
		aliceID: eur(5000),
		bobID:   eur(5000),
	}, nil)
	require.NoError(t, err)
	require.NoError(t, expenses.CancelExpense(ctx, groupID, aliceID, eventID))

	err = expenses.CancelExpense(ctx, groupID, bobID, eventID)
	require.ErrorIs(t, err, service.ErrNotExpenseCreator)
}

func TestListEvents_NewestFirst(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	id1, _ := expenses.AddExpense(ctx, groupID, aliceID, "First", aliceID, eur(6000), map[string]money.Money{
		aliceID: eur(3000),
		bobID:   eur(3000),
	}, nil)
	id2, _ := expenses.AddExpense(ctx, groupID, aliceID, "Second", aliceID, eur(4000), map[string]money.Money{
		aliceID: eur(2000),
		bobID:   eur(2000),
	}, nil)

	events, total, err := expenses.ListEvents(ctx, groupID, 10, 0, false)
	require.NoError(t, err, "list events: %v", err)
	require.Equal(t, 2, total, "expected total=2, got %d", total)
	// newest-first: second expense should come before first
	assert.Equal(t, id2, events[0].ID, "expected first result to be %s (second expense), got %s", id2, events[0].ID)
	assert.Equal(t, id1, events[1].ID, "expected second result to be %s (first expense), got %s", id1, events[1].ID)
}

func TestListEvents_Pagination(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	for i := 0; i < 5; i++ {
		_, err := expenses.AddExpense(ctx, groupID, aliceID, fmt.Sprintf("Expense %d", i), aliceID, eur(2000), map[string]money.Money{
			aliceID: eur(1000),
			bobID:   eur(1000),
		}, nil)
		require.NoError(t, err, "add expense %d: %v", i, err)
	}

	page1, total, err := expenses.ListEvents(ctx, groupID, 2, 0, false)
	require.NoError(t, err, "list page 1: %v", err)
	require.Equal(t, 5, total, "expected total=5, got %d", total)
	require.Len(t, page1, 2, "expected 2 events on page 1, got %d", len(page1))

	page3, _, err := expenses.ListEvents(ctx, groupID, 2, 4, false)
	require.NoError(t, err, "list page 3: %v", err)
	require.Len(t, page3, 1, "expected 1 event on last page, got %d", len(page3))

	empty, total2, err := expenses.ListEvents(ctx, groupID, 2, 10, false)
	require.NoError(t, err, "list beyond end: %v", err)
	require.Equal(t, 5, total2, "expected total=5, got %d", total2)
	require.Empty(t, empty, "expected empty slice, got %d events", len(empty))
}

func TestListEvents_ExcludesReversalAndCancelledExpense(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	kept, _ := expenses.AddExpense(ctx, groupID, aliceID, "Kept", aliceID, eur(6000), map[string]money.Money{
		aliceID: eur(3000),
		bobID:   eur(3000),
	}, nil)
	cancelled, _ := expenses.AddExpense(ctx, groupID, aliceID, "Cancelled", aliceID, eur(4000), map[string]money.Money{
		aliceID: eur(2000),
		bobID:   eur(2000),
	}, nil)
	require.NoError(t, expenses.CancelExpense(ctx, groupID, aliceID, cancelled))

	events, total, err := expenses.ListEvents(ctx, groupID, 10, 0, false)
	require.NoError(t, err, "list events: %v", err)
	require.Equal(t, 1, total, "total must count only the events actually returned")
	require.Len(t, events, 1)
	assert.Equal(t, kept, events[0].ID, "expected only the non-cancelled expense to survive")

	for _, e := range events {
		assert.NotEqual(t, domain.EventTypeReversal, e.Type, "reversal event leaked into filtered list")
		assert.NotEqual(t, cancelled, e.ID, "cancelled expense leaked into filtered list")
	}
}

func TestListEvents_IncludeReversedReturnsFullLog(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	kept, _ := expenses.AddExpense(ctx, groupID, aliceID, "Kept", aliceID, eur(6000), map[string]money.Money{
		aliceID: eur(3000),
		bobID:   eur(3000),
	}, nil)
	cancelled, _ := expenses.AddExpense(ctx, groupID, aliceID, "Cancelled", aliceID, eur(4000), map[string]money.Money{
		aliceID: eur(2000),
		bobID:   eur(2000),
	}, nil)
	require.NoError(t, expenses.CancelExpense(ctx, groupID, aliceID, cancelled))

	events, total, err := expenses.ListEvents(ctx, groupID, 10, 0, true)
	require.NoError(t, err, "list events: %v", err)
	require.Equal(t, 3, total, "expected the unfiltered log")
	require.Len(t, events, 3)

	// newest-first: reversal, cancelled expense, kept expense
	assert.Equal(t, domain.EventTypeReversal, events[0].Type)
	assert.Equal(t, cancelled, events[0].ReversedEventID, "reversal should point at the cancelled expense")
	assert.Equal(t, cancelled, events[1].ID)
	assert.Equal(t, kept, events[2].ID)
}

func TestListEvents_ExcludesReversedAcrossPagination(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	ids := make([]string, 0, 5)
	for i := 0; i < 5; i++ {
		id, err := expenses.AddExpense(ctx, groupID, aliceID, fmt.Sprintf("Expense %d", i), aliceID, eur(2000), map[string]money.Money{
			aliceID: eur(1000),
			bobID:   eur(1000),
		}, nil)
		require.NoError(t, err, "add expense %d: %v", i, err)
		ids = append(ids, id)
	}
	// cancel the newest expense: if filtering ran after pagination, page 1 would
	// be emptied by the dropped reversal + cancelled pair rather than backfilled.
	require.NoError(t, expenses.CancelExpense(ctx, groupID, aliceID, ids[4]))

	page1, total, err := expenses.ListEvents(ctx, groupID, 2, 0, false)
	require.NoError(t, err, "list page 1: %v", err)
	require.Equal(t, 4, total, "total should exclude the reversal and the expense it cancelled")
	require.Len(t, page1, 2, "page 1 must be a full page of surviving events")
	assert.Equal(t, ids[3], page1[0].ID)
	assert.Equal(t, ids[2], page1[1].ID)

	page2, _, err := expenses.ListEvents(ctx, groupID, 2, 2, false)
	require.NoError(t, err, "list page 2: %v", err)
	require.Len(t, page2, 2)
	assert.Equal(t, ids[1], page2[0].ID)
	assert.Equal(t, ids[0], page2[1].ID)
}

func TestListEvents_FilteringKeepsSettlements(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	settlements := service.NewSettlementService(st, zaptest.NewLogger(t))
	expenses := service.NewExpenseService(st, testDedupLookback, zaptest.NewLogger(t))

	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	cancelled, _ := expenses.AddExpense(ctx, groupID, aliceID, "Cancelled", aliceID, eur(4000), map[string]money.Money{
		aliceID: eur(2000),
		bobID:   eur(2000),
	}, nil)
	require.NoError(t, settlements.AddSettlement(ctx, groupID, bobID, bobID, aliceID, eur(5000)))
	require.NoError(t, expenses.CancelExpense(ctx, groupID, aliceID, cancelled))

	events, total, err := expenses.ListEvents(ctx, groupID, 10, 0, false)
	require.NoError(t, err, "list events: %v", err)
	require.Equal(t, 1, total, "settlement should survive reversal filtering")
	require.Len(t, events, 1)
	assert.Equal(t, domain.EventTypeSettlement, events[0].Type)
	assert.Equal(t, bobID, events[0].From)
	assert.Equal(t, aliceID, events[0].To)
}

func TestAddExpense_WithOriginalExpense(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	orig := &money.Money{Amount: 10001, Currency: "USD"}
	eventID, err := expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(5000), map[string]money.Money{
		aliceID: eur(2500),
		bobID:   eur(2500),
	}, orig)
	require.NoError(t, err)
	require.NotEmpty(t, eventID)

	events, _, err := expenses.ListEvents(ctx, groupID, 10, 0, false)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, &money.Money{Amount: 10001, Currency: "USD"}, events[0].OriginalExpense)
}

func TestAddExpense_RejectsWrongCurrency(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroupIn(t, auth, invites, groups, "GBP")

	_, err := expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(10000), map[string]money.Money{
		aliceID: eur(5000),
		bobID:   eur(5000),
	}, nil)
	require.EqualError(t, err, "amount currency EUR does not match group currency GBP")
}

func TestAddExpense_RejectsNonPositiveAmount(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, _ := registerAndCreateGroup(t, auth, invites, groups)

	for _, amount := range []int64{0, -100} {
		_, err := expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(amount), map[string]money.Money{
			aliceID: eur(amount),
		}, nil)
		assert.ErrorContains(t, err, "positive", "amount %d", amount)
	}
}

func TestAddExpense_PaidByNotMember(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	_, err := expenses.AddExpense(context.Background(), groupID, aliceID, "Dinner", "alice", eur(1000),
		map[string]money.Money{aliceID: eur(500), bobID: eur(500)}, nil)
	require.ErrorContains(t, err, "paidBy must be a group member")

	events, total, err := expenses.ListEvents(context.Background(), groupID, 20, 0, true)
	require.NoError(t, err)
	assert.Zero(t, total)
	assert.Empty(t, events)
}

// backdateEvent moves the event's CreatedAt into the past by age.
func backdateEvent(t *testing.T, st localstore.Store, groupID, eventID string, age time.Duration) {
	t.Helper()
	ctx := context.Background()
	key := "groups/" + groupID + ".json"

	data, _, err := st.ReadObject(ctx, key)
	require.NoError(t, err)
	var g domain.Group
	require.NoError(t, json.Unmarshal(data, &g))

	found := false
	for i := range g.Events {
		if g.Events[i].ID == eventID {
			g.Events[i].CreatedAt = time.Now().UTC().Add(-age)
			found = true
		}
	}
	require.True(t, found, "event %s not found", eventID)

	data, err = json.Marshal(g)
	require.NoError(t, err)
	require.NoError(t, st.ForceWriteObject(ctx, key, data))
}

// addDinner adds a EUR 100.00 "Dinner" expense, paid by alice and split evenly.
func addDinner(expenses *service.ExpenseService, groupID, aliceID, bobID string) (string, error) {
	return expenses.AddExpense(context.Background(), groupID, aliceID, "Dinner", aliceID, eur(10000), map[string]money.Money{
		aliceID: eur(5000),
		bobID:   eur(5000),
	}, nil)
}

func TestAddExpense_DuplicateRejected(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	_, err := addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)

	_, err = addDinner(expenses, groupID, aliceID, bobID)
	require.ErrorIs(t, err, service.ErrDuplicateExpense)

	_, total, err := expenses.ListEvents(ctx, groupID, 10, 0, true)
	require.NoError(t, err)
	assert.Equal(t, 1, total)
}

func TestAddExpense_DifferentDescriptionAllowed(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)
	splits := map[string]money.Money{aliceID: eur(5000), bobID: eur(5000)}

	for _, description := range []string{"Dinner", "Dinner ", "dinner"} {
		_, err := expenses.AddExpense(ctx, groupID, aliceID, description, aliceID, eur(10000), splits, nil)
		require.NoError(t, err, "description %q", description)
	}
}

func TestAddExpense_DifferentAmountAllowed(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	_, err := addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)

	_, err = expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(10001), map[string]money.Money{
		aliceID: eur(5000),
		bobID:   eur(5001),
	}, nil)
	require.NoError(t, err)
}

func TestAddExpense_DuplicateOfCancelledAllowed(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	eventID, err := addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)
	require.NoError(t, expenses.CancelExpense(ctx, groupID, aliceID, eventID))

	_, err = addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)

	_, err = addDinner(expenses, groupID, aliceID, bobID)
	require.ErrorIs(t, err, service.ErrDuplicateExpense)
}

func TestAddExpense_DuplicateOutsideLookbackAllowed(t *testing.T) {
	auth, invites, groups, expenses, st := setupExpenseTestWithStore(t)
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	eventID, err := addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)
	backdateEvent(t, st, groupID, eventID, 61*time.Minute)

	_, err = addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)
}

func TestAddExpense_DuplicateInsideLookbackRejected(t *testing.T) {
	auth, invites, groups, expenses, st := setupExpenseTestWithStore(t)
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	eventID, err := addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)
	backdateEvent(t, st, groupID, eventID, 59*time.Minute)

	_, err = addDinner(expenses, groupID, aliceID, bobID)
	require.ErrorIs(t, err, service.ErrDuplicateExpense)
}

func TestAddExpense_DuplicateComparesEnteredAmount(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)
	original := &money.Money{Amount: 10000, Currency: "USD"}

	_, err := expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(9000), map[string]money.Money{
		aliceID: eur(4500),
		bobID:   eur(4500),
	}, original)
	require.NoError(t, err)

	// The exchange rate has moved, but the entered amount is the same.
	_, err = expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(9100), map[string]money.Money{
		aliceID: eur(4550),
		bobID:   eur(4550),
	}, original)
	require.ErrorIs(t, err, service.ErrDuplicateExpense)
}

func TestAddExpense_DifferentEnteredCurrencyAllowed(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)
	splits := map[string]money.Money{aliceID: eur(4500), bobID: eur(4500)}

	_, err := addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)

	_, err = expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(9000), splits, &money.Money{Amount: 10000, Currency: "USD"})
	require.NoError(t, err)

	_, err = expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(9000), splits, nil)
	require.NoError(t, err)
}

func TestAddExpense_DuplicateIgnoresPayerAndSplits(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	_, err := addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)

	_, err = expenses.AddExpense(ctx, groupID, bobID, "Dinner", bobID, eur(10000), map[string]money.Money{
		aliceID: eur(2500),
		bobID:   eur(7500),
	}, nil)
	require.ErrorIs(t, err, service.ErrDuplicateExpense)
}

func TestAddExpense_DuplicateInOtherGroupAllowed(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)
	otherID, err := groups.CreateGroup(ctx, aliceID, "Other", "EUR", []string{bobID})
	require.NoError(t, err)

	_, err = addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)

	_, err = addDinner(expenses, otherID, aliceID, bobID)
	require.NoError(t, err)
}

func TestAddExpense_SettlementDoesNotBlock(t *testing.T) {
	auth, invites, groups, expenses, st := setupExpenseTestWithStore(t)
	ctx := context.Background()
	settlements := service.NewSettlementService(st, zaptest.NewLogger(t))
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	require.NoError(t, settlements.AddSettlement(ctx, groupID, bobID, bobID, aliceID, eur(10000)))

	// Same description (a settlement has none) and amount as the settlement, so
	// only the event type tells them apart.
	_, err := expenses.AddExpense(ctx, groupID, aliceID, "", aliceID, eur(10000), map[string]money.Money{
		aliceID: eur(5000),
		bobID:   eur(5000),
	}, nil)
	require.NoError(t, err)
}

func TestAddExpense_ZeroLookbackDisablesCheck(t *testing.T) {
	auth, invites, groups, _, st := setupExpenseTestWithStore(t)
	expenses := service.NewExpenseService(st, 0, zaptest.NewLogger(t))
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	_, err := addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)

	_, err = addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)
}

// beforeFirstWriteStore wraps a store.Store and runs hook ahead of the first
// WriteObject call, then delegates every call to the underlying store.
type beforeFirstWriteStore struct {
	localstore.Store
	hook    func()
	written int
}

func (s *beforeFirstWriteStore) WriteObject(ctx context.Context, key string, data []byte, etag string) error {
	s.written++
	if s.written == 1 {
		s.hook()
	}
	return s.Store.WriteObject(ctx, key, data, etag)
}

func TestAddExpense_DuplicateDetectedOnConflictRetry(t *testing.T) {
	auth, invites, groups, expenses, st := setupExpenseTestWithStore(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	// The identical expense lands between the read and the write of the call
	// under test, so only its retry can see it.
	racing := service.NewExpenseService(&beforeFirstWriteStore{Store: st, hook: func() {
		_, err := addDinner(expenses, groupID, aliceID, bobID)
		require.NoError(t, err)
	}}, testDedupLookback, zaptest.NewLogger(t))

	_, err := addDinner(racing, groupID, aliceID, bobID)
	require.ErrorIs(t, err, service.ErrDuplicateExpense)

	_, total, err := expenses.ListEvents(ctx, groupID, 10, 0, true)
	require.NoError(t, err)
	assert.Equal(t, 1, total)
}

func TestAddExpense_InvalidDuplicateReportsValidationError(t *testing.T) {
	auth, invites, groups, expenses := setupExpenseTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	_, err := addDinner(expenses, groupID, aliceID, bobID)
	require.NoError(t, err)

	_, err = expenses.AddExpense(ctx, groupID, aliceID, "Dinner", aliceID, eur(10000), map[string]money.Money{
		aliceID: eur(4000),
		bobID:   eur(4000),
	}, nil)
	require.Error(t, err)
	require.NotErrorIs(t, err, service.ErrDuplicateExpense)
}
