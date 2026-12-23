// billsplit/internal/service/groups_test.go
package service_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest"
	"go.uber.org/zap/zaptest/observer"
)

func setupGroupTest(t *testing.T) (*service.AuthService, *service.InviteService, *service.GroupService) {
	t.Helper()
	st := newTestStore(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	return auth, invites, groups
}

func TestCreateGroup(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	ctx := context.Background()

	code, _ := invites.GenerateInvite(ctx, false)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)

	id, err := groups.CreateGroup(ctx, alice.Claims.UserID, "Barcelona", "EUR", []string{})
	require.NoError(t, err, "create group: %v", err)
	require.NotEmpty(t, id, "expected non-empty group ID")
}

func TestCreateGroup_UnknownMember(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	ctx := context.Background()

	code, _ := invites.GenerateInvite(ctx, false)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)

	_, err = groups.CreateGroup(ctx, alice.Claims.UserID, "Trip", "EUR", []string{"bob"})
	require.Error(t, err, "expected error for unknown member")
}

func TestCreateGroup_DuplicateInMembers(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	ctx := context.Background()

	code, _ := invites.GenerateInvite(ctx, false)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)

	_, err = groups.CreateGroup(ctx, alice.Claims.UserID, "Trip", "EUR", []string{"bob", "bob"})
	require.ErrorIs(t, err, service.ErrDuplicateMembers)
}

func TestCreateGroup_CreatorListedInMembers(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	ctx := context.Background()

	code, _ := invites.GenerateInvite(ctx, false)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)

	_, err = groups.CreateGroup(ctx, alice.Claims.UserID, "Trip", "EUR", []string{alice.Claims.UserID})
	require.ErrorIs(t, err, service.ErrDuplicateMembers)
}

func TestListGroups(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	ctx := context.Background()

	code, _ := invites.GenerateInvite(ctx, false)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)

	id, _ := groups.CreateGroup(ctx, alice.Claims.UserID, "Barcelona", "EUR", []string{})
	list, err := groups.ListGroups(ctx, alice.Claims.UserID)
	require.NoError(t, err, "list: %v", err)
	require.Len(t, list, 1)
	assert.Equal(t, id, list[0].ID, "expected 1 group with id %s, got %v", id, list)
}

func TestGetGroup(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	ctx := context.Background()

	code, _ := invites.GenerateInvite(ctx, false)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)

	id, _ := groups.CreateGroup(ctx, alice.Claims.UserID, "Barcelona", "EUR", []string{})
	detail, err := groups.GetGroup(ctx, id)
	require.NoError(t, err, "get: %v", err)
	assert.Equal(t, "Barcelona", detail.Name)
	require.Len(t, detail.Members, 1)
	assert.Equal(t, alice.Claims.UserID, detail.Members[0].ID, "unexpected members: %v", detail.Members)
}

func TestGetGroup_IncludesSettlements(t *testing.T) {
	// Use a single shared store so all services see the same state.
	st := newTestStore(t)
	ctx := context.Background()
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	expenses := service.NewExpenseService(st, testDedupLookback, zaptest.NewLogger(t))

	codeA, _ := invites.GenerateInvite(ctx, false)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", codeA)
	require.NoError(t, err)
	codeB, _ := invites.GenerateInvite(ctx, false)
	bob, err := auth.RegisterWithGoogle(ctx, "bob", "bob", codeB)
	require.NoError(t, err)

	gid, err := groups.CreateGroup(ctx, alice.Claims.UserID, "Trip", "EUR", []string{bob.Claims.UserID})
	require.NoError(t, err, "create group")

	// alice pays 100, split evenly → alice net +50, bob net -50
	_, err = expenses.AddExpense(ctx, gid, alice.Claims.UserID, "Dinner", alice.Claims.UserID, eur(10000), map[string]money.Money{
		alice.Claims.UserID: eur(5000),
		bob.Claims.UserID:   eur(5000),
	}, nil)
	require.NoError(t, err, "add expense")

	detail, err := groups.GetGroup(ctx, gid)
	require.NoError(t, err, "get group")
	require.Len(t, detail.Settlements, 1, "want 1 settlement, got %d: %v", len(detail.Settlements), detail.Settlements)
	s := detail.Settlements[0]
	assert.Equal(t, bob.Claims.UserID, s.From, "unexpected settlement From: %+v", s)
	assert.Equal(t, alice.Claims.UserID, s.To, "unexpected settlement To: %+v", s)
	assert.Equal(t, eur(5000), s.Amount, "unexpected settlement Amount: %+v", s)
}

// TestListGroups_WarnsOnMissingGroup verifies that ListGroups emits a Warn log
// when a group ID present in users.json has no corresponding group object in S3.
func TestListGroups_WarnsOnMissingGroup(t *testing.T) {
	core, logs := observer.New(zapcore.WarnLevel)
	logger := zap.New(core)

	st := newTestStore(t)
	ctx := context.Background()

	// Write a users.json where alice holds a group ID that has no group object in S3.
	ud := domain.UsersData{
		Users: []domain.User{
			{ID: "alice-id", Username: "alice", GroupIDs: []string{"nonexistent-id"}, IsAdmin: false},
		},
		Invites: []domain.Invite{},
	}
	data, err := json.Marshal(ud)
	require.NoError(t, err)
	require.NoError(t, st.ForceWriteObject(ctx, "users.json", data))

	groups := service.NewGroupService(st, logger)
	list, err := groups.ListGroups(ctx, "alice-id")
	require.NoError(t, err, "ListGroups should not return an error when a group is missing")
	require.Empty(t, list, "missing group should be skipped, not returned")

	require.Equal(t, 1, logs.Len(), "expected exactly 1 warn log for the skipped group")
	entry := logs.All()[0]
	require.Equal(t, "cannot read group, skipping", entry.Message)
	require.Equal(t, "nonexistent-id", entry.ContextMap()["group_id"],
		"log should identify the missing group by ID")
}

func TestDeleteGroup_AllBalancesZero(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	ctx := context.Background()

	code, _ := invites.GenerateInvite(ctx, false)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)

	id, err := groups.CreateGroup(ctx, alice.Claims.UserID, "Barcelona", "EUR", []string{})
	require.NoError(t, err)

	err = groups.DeleteGroup(ctx, id)
	require.NoError(t, err, "delete with zero balances should succeed")

	list, err := groups.ListGroups(ctx, alice.Claims.UserID)
	require.NoError(t, err)
	require.Empty(t, list, "group should be removed from alice's list after delete")
}

func TestDeleteGroup_OutstandingBalances(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	expenses := service.NewExpenseService(st, testDedupLookback, zaptest.NewLogger(t))

	codeA, _ := invites.GenerateInvite(ctx, false)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", codeA)
	require.NoError(t, err)
	codeB, _ := invites.GenerateInvite(ctx, false)
	bob, err := auth.RegisterWithGoogle(ctx, "bob", "bob", codeB)
	require.NoError(t, err)

	gid, err := groups.CreateGroup(ctx, alice.Claims.UserID, "Trip", "EUR", []string{bob.Claims.UserID})
	require.NoError(t, err)

	_, err = expenses.AddExpense(ctx, gid, alice.Claims.UserID, "Dinner", alice.Claims.UserID, eur(10000), map[string]money.Money{
		alice.Claims.UserID: eur(5000),
		bob.Claims.UserID:   eur(5000),
	}, nil)
	require.NoError(t, err)

	err = groups.DeleteGroup(ctx, gid)
	require.ErrorIs(t, err, service.ErrOutstandingBalances)
}

func TestDeleteGroup_NotFound(t *testing.T) {
	_, _, groups := setupGroupTest(t)
	ctx := context.Background()

	err := groups.DeleteGroup(ctx, "nonexistent-id")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestCreateGroup_RejectsUsername(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	alice := registerUser(t, auth, invites, "alice")
	registerUser(t, auth, invites, "bob")

	_, err := groups.CreateGroup(context.Background(), alice.Claims.UserID, "Trip", "EUR", []string{"bob"})
	require.ErrorIs(t, err, service.ErrUnknownMembers)
}

func TestGetGroup_MembersCarryUsernames(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	alice := registerUser(t, auth, invites, "alice").Claims
	bob := registerUser(t, auth, invites, "bob").Claims
	id, err := groups.CreateGroup(context.Background(), alice.UserID, "Trip", "EUR", []string{bob.UserID})
	require.NoError(t, err)

	detail, err := groups.GetGroup(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, []domain.Member{
		{ID: alice.UserID, Username: "alice"},
		{ID: bob.UserID, Username: "bob"},
	}, detail.Members)
	assert.Contains(t, detail.Balances, alice.UserID)
}

func TestGetGroup_UnknownMemberFallsBackToID(t *testing.T) {
	st := newTestStore(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	registerUser(t, auth, invites, "alice")
	raw, err := json.Marshal(domain.Group{Name: "Old", Currency: "EUR", Members: []string{"ghost-id"}, Events: []domain.Event{}})
	require.NoError(t, err)
	require.NoError(t, st.ForceWriteObject(context.Background(), "groups/g1.json", raw))

	detail, err := groups.GetGroup(context.Background(), "g1")
	require.NoError(t, err)
	assert.Equal(t, []domain.Member{{ID: "ghost-id", Username: "ghost-id"}}, detail.Members)
}

func TestCreateGroup_InvalidCurrency(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	ctx := context.Background()
	alice := registerUser(t, auth, invites, "alice")

	for _, currency := range []string{"eur", ""} {
		_, err := groups.CreateGroup(ctx, alice.Claims.UserID, "Trip", currency, []string{})
		assert.ErrorIs(t, err, service.ErrInvalidCurrency, "currency %q", currency)
	}
}

func TestLeaveGroup_OutstandingBalanceMessage(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	expenses := service.NewExpenseService(st, testDedupLookback, zaptest.NewLogger(t))
	gid, aliceID, bobID := registerAndCreateGroupIn(t, auth, invites, groups, "GBP")

	gbp := func(n int64) money.Money { return money.New(n, "GBP") }
	_, err := expenses.AddExpense(ctx, gid, aliceID, "Dinner", aliceID, gbp(2500), map[string]money.Money{
		aliceID: gbp(1250),
		bobID:   gbp(1250),
	}, nil)
	require.NoError(t, err)

	err = groups.LeaveGroup(ctx, gid, aliceID)
	require.ErrorContains(t, err, "GBP 12.50")
}

// A stored event in another currency makes balances uncomputable.
func TestGroupWithMismatchedEventCurrency(t *testing.T) {
	core, logs := observer.New(zapcore.WarnLevel)
	st := newTestStore(t)
	ctx := context.Background()
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zap.New(core))
	gid, aliceID, bobID := registerAndCreateGroupIn(t, auth, invites, groups, "GBP")

	data, err := json.Marshal(domain.Group{
		Name:     "Trip",
		Members:  []string{aliceID, bobID},
		Currency: "GBP",
		Events: []domain.Event{{
			ID: "e1", Type: domain.EventTypeSettlement, From: bobID, To: aliceID, Amount: eur(100),
		}},
	})
	require.NoError(t, err)
	require.NoError(t, st.ForceWriteObject(ctx, "groups/"+gid+".json", data))

	list, err := groups.ListGroups(ctx, aliceID)
	require.NoError(t, err)
	assert.Empty(t, list)
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, gid, logs.All()[0].ContextMap()["group_id"])

	_, err = groups.GetGroup(ctx, gid)
	assert.ErrorIs(t, err, money.ErrCurrencyMismatch)
	assert.ErrorIs(t, groups.LeaveGroup(ctx, gid, aliceID), money.ErrCurrencyMismatch)
	assert.ErrorIs(t, groups.DeleteGroup(ctx, gid), money.ErrCurrencyMismatch)
}

func TestListAllGroups(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	ctx := context.Background()
	// bob registers before alice, so the member order needs a sort.
	ids := registerUsers(t, auth, invites, "bob", "alice", "carol")

	zebraID, err := groups.CreateGroup(ctx, ids["alice"], "Zebra", "GBP", []string{ids["bob"]})
	require.NoError(t, err)
	_, err = groups.CreateGroup(ctx, ids["carol"], "Apple", "EUR", []string{})
	require.NoError(t, err)
	_, err = groups.CreateGroup(ctx, ids["carol"], "apple", "USD", []string{ids["alice"]})
	require.NoError(t, err)

	result, err := groups.ListAllGroups(ctx)
	require.NoError(t, err)
	require.Len(t, result, 3)

	// The sort ignores case, so the two apple groups are in ID order.
	assert.ElementsMatch(t, []string{"Apple", "apple"}, []string{result[0].Name, result[1].Name})
	assert.Less(t, result[0].ID, result[1].ID)
	assert.Equal(t, service.AdminGroupSummary{
		ID:       zebraID,
		Name:     "Zebra",
		Currency: "GBP",
		Members: []domain.Member{
			{ID: ids["alice"], Username: "alice"},
			{ID: ids["bob"], Username: "bob"},
		},
	}, result[2])
}

func TestListAllGroups_OmitsDeletedGroup(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice")

	keptID, err := groups.CreateGroup(ctx, ids["alice"], "Kept", "EUR", []string{})
	require.NoError(t, err)
	deletedID, err := groups.CreateGroup(ctx, ids["alice"], "Deleted", "EUR", []string{})
	require.NoError(t, err)
	require.NoError(t, groups.DeleteGroup(ctx, deletedID))

	result, err := groups.ListAllGroups(ctx)
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, keptID, result[0].ID)
}

func TestListAllGroups_MembersComeFromUserRecords(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice", "bob")

	gid, err := groups.CreateGroup(ctx, ids["alice"], "Trip", "EUR", []string{ids["bob"]})
	require.NoError(t, err)
	require.NoError(t, groups.LeaveGroup(ctx, gid, ids["bob"]))

	result, err := groups.ListAllGroups(ctx)
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, []domain.Member{{ID: ids["alice"], Username: "alice"}}, result[0].Members)
}

func TestListAllGroups_SkipsUnreadableGroup(t *testing.T) {
	core, logs := observer.New(zapcore.WarnLevel)
	st := newTestStore(t)
	ctx := context.Background()
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zap.New(core))
	ids := registerUsers(t, auth, invites, "alice")

	gid, err := groups.CreateGroup(ctx, ids["alice"], "Trip", "EUR", []string{})
	require.NoError(t, err)

	// alice also holds a group ID that has no group object in S3.
	data, err := json.Marshal(domain.UsersData{
		Users: []domain.User{
			{ID: ids["alice"], Username: "alice", GroupIDs: []string{gid, "missing"}},
		},
		Invites: []domain.Invite{},
	})
	require.NoError(t, err)
	require.NoError(t, st.ForceWriteObject(ctx, "users.json", data))

	result, err := groups.ListAllGroups(ctx)
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, gid, result[0].ID)

	require.Equal(t, 1, logs.Len(), "expected exactly 1 warn log for the skipped group")
	assert.Equal(t, "missing", logs.All()[0].ContextMap()["group_id"])
}

func TestListAllGroups_EmptyStore(t *testing.T) {
	_, _, groups := setupGroupTest(t)

	result, err := groups.ListAllGroups(context.Background())
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Empty(t, result)
}

func TestListAllGroups_UsersWithoutGroups(t *testing.T) {
	auth, invites, groups := setupGroupTest(t)
	registerUsers(t, auth, invites, "alice")

	result, err := groups.ListAllGroups(context.Background())
	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Empty(t, result)
}

// setupFavouriteTest creates group A shared by alice and bob, and group B with alice alone.
func setupFavouriteTest(t *testing.T) (groups *service.GroupService, preferences *service.PreferencesService, users *service.UserService, ids map[string]string, idA, idB string) {
	t.Helper()
	auth, invites, groups, preferences, users := setupPreferencesTest(t)
	ctx := context.Background()
	ids = registerUsers(t, auth, invites, "alice", "bob")
	idA, err := groups.CreateGroup(ctx, ids["alice"], "A", "EUR", []string{ids["bob"]})
	require.NoError(t, err)
	idB, err = groups.CreateGroup(ctx, ids["alice"], "B", "EUR", []string{})
	require.NoError(t, err)
	return groups, preferences, users, ids, idA, idB
}

func setFavourite(t *testing.T, preferences *service.PreferencesService, userID, groupID string) {
	t.Helper()
	_, err := preferences.SetPreferences(context.Background(), userID, service.UserPreferences{FavouriteGroupID: groupID})
	require.NoError(t, err)
}

func assertFavourite(t *testing.T, users *service.UserService, userID, groupID string) {
	t.Helper()
	me, err := users.Me(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, groupID, me.Preferences.FavouriteGroupID, "favourite of %s", userID)
}

func TestDeleteGroup_ClearsFavourite(t *testing.T) {
	groups, preferences, users, ids, idA, _ := setupFavouriteTest(t)
	setFavourite(t, preferences, ids["alice"], idA)
	setFavourite(t, preferences, ids["bob"], idA)

	require.NoError(t, groups.DeleteGroup(context.Background(), idA))

	assertFavourite(t, users, ids["alice"], "")
	assertFavourite(t, users, ids["bob"], "")
}

func TestDeleteGroup_KeepsOtherFavourite(t *testing.T) {
	groups, preferences, users, ids, idA, idB := setupFavouriteTest(t)
	setFavourite(t, preferences, ids["alice"], idB)
	setFavourite(t, preferences, ids["bob"], idA)

	require.NoError(t, groups.DeleteGroup(context.Background(), idA))

	assertFavourite(t, users, ids["alice"], idB)
}

func TestLeaveGroup_ClearsOnlyLeaversFavourite(t *testing.T) {
	groups, preferences, users, ids, idA, _ := setupFavouriteTest(t)
	setFavourite(t, preferences, ids["alice"], idA)
	setFavourite(t, preferences, ids["bob"], idA)

	require.NoError(t, groups.LeaveGroup(context.Background(), idA, ids["bob"]))

	assertFavourite(t, users, ids["bob"], "")
	assertFavourite(t, users, ids["alice"], idA)
}
