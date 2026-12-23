// billsplit/internal/service/users_test.go
package service_test

import (
	"context"
	"testing"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

type usersTest struct {
	auth        *service.AuthService
	invites     *service.InviteService
	groups      *service.GroupService
	preferences *service.PreferencesService
	users       *service.UserService
}

func setupUsersTest(t *testing.T) usersTest {
	t.Helper()
	st := testutil.NewTestStore(t)
	logger := zaptest.NewLogger(t)
	return usersTest{
		auth:        service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, logger),
		invites:     service.NewInviteService(st, logger),
		groups:      service.NewGroupService(st, logger),
		preferences: service.NewPreferencesService(st, logger),
		users:       service.NewUserService(st, logger),
	}
}

func TestMe_ReturnsProfile(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	code, err := s.invites.GenerateInvite(ctx, true)
	require.NoError(t, err)
	session, err := s.auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)

	me, err := s.users.Me(ctx, session.Claims.UserID)
	require.NoError(t, err)
	assert.Equal(t, service.Profile{
		ID:          session.Claims.UserID,
		Username:    "alice",
		IsAdmin:     true,
		Permissions: domain.Permissions{},
		Preferences: service.UserPreferences{},
	}, me)
}

func TestMe_IncludesPreferences(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	ids := registerUsers(t, s.auth, s.invites, "alice")
	groupID, err := s.groups.CreateGroup(ctx, ids["alice"], "Trip", "EUR", []string{})
	require.NoError(t, err)
	_, err = s.preferences.SetPreferences(ctx, ids["alice"], service.UserPreferences{FavouriteGroupID: groupID})
	require.NoError(t, err)

	me, err := s.users.Me(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, groupID, me.Preferences.FavouriteGroupID)
}

func TestMe_UnknownUser(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()

	// users.json does not exist yet.
	_, err := s.users.Me(ctx, "nobody")
	require.ErrorIs(t, err, service.ErrUserNotFound)

	registerUsers(t, s.auth, s.invites, "alice")

	_, err = s.users.Me(ctx, "nobody")
	require.ErrorIs(t, err, service.ErrUserNotFound)
}

func TestSetPermissions_PersistsAndClears(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	ids := registerUsers(t, s.auth, s.invites, "bob")

	got, err := s.users.SetPermissions(ctx, ids["bob"], domain.Permissions{Invite: true})
	require.NoError(t, err)
	assert.Equal(t, domain.Permissions{Invite: true}, got)
	me, err := s.users.Me(ctx, ids["bob"])
	require.NoError(t, err)
	assert.True(t, me.Permissions.Invite)

	_, err = s.users.SetPermissions(ctx, ids["bob"], domain.Permissions{})
	require.NoError(t, err)
	me, err = s.users.Me(ctx, ids["bob"])
	require.NoError(t, err)
	assert.False(t, me.Permissions.Invite)
}

func TestSetPermissions_KeepsOtherFields(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	ids := registerUsers(t, s.auth, s.invites, "alice", "bob")
	groupID, err := s.groups.CreateGroup(ctx, ids["bob"], "Trip", "EUR", []string{})
	require.NoError(t, err)
	_, err = s.preferences.SetPreferences(ctx, ids["bob"], service.UserPreferences{FavouriteGroupID: groupID})
	require.NoError(t, err)

	_, err = s.users.SetPermissions(ctx, ids["bob"], domain.Permissions{Invite: true})
	require.NoError(t, err)

	bob, err := s.users.Me(ctx, ids["bob"])
	require.NoError(t, err)
	assert.Equal(t, groupID, bob.Preferences.FavouriteGroupID)
	assert.Equal(t, "bob", bob.Username)
	alice, err := s.users.Me(ctx, ids["alice"])
	require.NoError(t, err)
	assert.False(t, alice.Permissions.Invite)
}

func TestSetPermissions_UnknownUser(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()

	// users.json does not exist yet.
	_, err := s.users.SetPermissions(ctx, "nobody", domain.Permissions{Invite: true})
	require.ErrorIs(t, err, service.ErrUserNotFound)

	registerUsers(t, s.auth, s.invites, "alice")

	_, err = s.users.SetPermissions(ctx, "nobody", domain.Permissions{Invite: true})
	require.ErrorIs(t, err, service.ErrUserNotFound)
}

func TestListUsers_IncludesPermissions(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	ids := registerUsers(t, s.auth, s.invites, "alice", "bob")
	_, err := s.users.SetPermissions(ctx, ids["bob"], domain.Permissions{Invite: true})
	require.NoError(t, err)

	summaries, err := s.auth.ListUsers(ctx)
	require.NoError(t, err)
	invite := make(map[string]bool, len(summaries))
	for _, u := range summaries {
		invite[u.Username] = u.Permissions.Invite
	}
	assert.Equal(t, map[string]bool{"alice": false, "bob": true}, invite)
}
