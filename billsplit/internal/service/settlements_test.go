// billsplit/internal/service/settlements_test.go
package service_test

import (
	"context"
	"testing"

	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

func setupSettlementTest(t *testing.T) (*service.AuthService, *service.InviteService, *service.GroupService, *service.SettlementService) {
	t.Helper()
	st := newTestStore(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	settlements := service.NewSettlementService(st, zaptest.NewLogger(t))
	return auth, invites, groups, settlements
}

func TestAddSettlement(t *testing.T) {
	auth, invites, groups, settlements := setupSettlementTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	err := settlements.AddSettlement(ctx, groupID, bobID, bobID, aliceID, eur(5000))
	require.NoError(t, err, "add settlement: %v", err)
}

func TestAddSettlement_GroupNotFound(t *testing.T) {
	_, _, _, settlements := setupSettlementTest(t)
	ctx := context.Background()

	err := settlements.AddSettlement(ctx, "nonexistent-group", "bob", "bob", "alice", eur(5000))
	require.Error(t, err, "expected error for nonexistent group")
}

func TestAddSettlement_AppearsInListEvents(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	settlements := service.NewSettlementService(st, zaptest.NewLogger(t))
	expenses := service.NewExpenseService(st, testDedupLookback, zaptest.NewLogger(t))

	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	err := settlements.AddSettlement(ctx, groupID, bobID, bobID, aliceID, eur(5000))
	require.NoError(t, err, "add settlement: %v", err)

	events, total, err := expenses.ListEvents(ctx, groupID, 10, 0, false)
	require.NoError(t, err, "list events: %v", err)
	require.Equal(t, 1, total, "expected total=1, got %d", total)
	require.Len(t, events, 1, "expected 1 event, got %d", len(events))
	assert.Equal(t, bobID, events[0].From, "unexpected settlement event: %+v", events[0])
	assert.Equal(t, aliceID, events[0].To, "unexpected settlement event: %+v", events[0])
}

func TestAddSettlement_RejectsWrongCurrency(t *testing.T) {
	auth, invites, groups, settlements := setupSettlementTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroupIn(t, auth, invites, groups, "GBP")

	err := settlements.AddSettlement(ctx, groupID, bobID, bobID, aliceID, eur(100))
	require.EqualError(t, err, "amount currency EUR does not match group currency GBP")
}

func TestAddSettlement_RejectsNonPositiveAmount(t *testing.T) {
	auth, invites, groups, settlements := setupSettlementTest(t)
	ctx := context.Background()
	groupID, aliceID, bobID := registerAndCreateGroup(t, auth, invites, groups)

	for _, amount := range []int64{0, -100} {
		err := settlements.AddSettlement(ctx, groupID, bobID, bobID, aliceID, eur(amount))
		assert.EqualError(t, err, "amount must be positive", "amount %d", amount)
	}
}
