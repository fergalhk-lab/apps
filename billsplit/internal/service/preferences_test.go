// billsplit/internal/service/preferences_test.go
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

func setupPreferencesTest(t *testing.T) (*service.AuthService, *service.InviteService, *service.GroupService, *service.PreferencesService, *service.UserService) {
	t.Helper()
	st := newTestStore(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	preferences := service.NewPreferencesService(st, zaptest.NewLogger(t))
	users := service.NewUserService(st, zaptest.NewLogger(t))
	return auth, invites, groups, preferences, users
}

func registerUsers(t *testing.T, auth *service.AuthService, invites *service.InviteService, names ...string) map[string]string {
	t.Helper()
	ctx := context.Background()
	ids := make(map[string]string, len(names))
	for _, name := range names {
		code, err := invites.GenerateInvite(ctx, false)
		require.NoError(t, err)
		session, err := auth.RegisterWithGoogle(ctx, name, name, code)
		require.NoError(t, err)
		ids[name] = session.Claims.UserID
	}
	return ids
}

func TestSetPreferences_SetsAndClears(t *testing.T) {
	auth, invites, groups, preferences, users := setupPreferencesTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice")
	id, err := groups.CreateGroup(ctx, ids["alice"], "Trip", "EUR", []string{})
	require.NoError(t, err)

	got, err := preferences.SetPreferences(ctx, ids["alice"], service.UserPreferences{FavouriteGroupID: id})
	require.NoError(t, err)
	assert.Equal(t, id, got.FavouriteGroupID)
	me, err := users.Me(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, id, me.Preferences.FavouriteGroupID)

	_, err = preferences.SetPreferences(ctx, ids["alice"], service.UserPreferences{})
	require.NoError(t, err)
	me, err = users.Me(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, "", me.Preferences.FavouriteGroupID)
}

func TestSetPreferences_NotMember(t *testing.T) {
	auth, invites, groups, preferences, users := setupPreferencesTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice", "bob")
	bobsGroupID, err := groups.CreateGroup(ctx, ids["bob"], "Trip", "EUR", []string{})
	require.NoError(t, err)

	_, err = preferences.SetPreferences(ctx, ids["alice"], service.UserPreferences{FavouriteGroupID: bobsGroupID})
	assert.ErrorIs(t, err, service.ErrNotGroupMember)
	me, err := users.Me(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, "", me.Preferences.FavouriteGroupID)
}

func TestSetPreferences_PerUser(t *testing.T) {
	auth, invites, groups, preferences, users := setupPreferencesTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice", "bob")
	id, err := groups.CreateGroup(ctx, ids["alice"], "Trip", "EUR", []string{ids["bob"]})
	require.NoError(t, err)

	_, err = preferences.SetPreferences(ctx, ids["alice"], service.UserPreferences{FavouriteGroupID: id})
	require.NoError(t, err)
	me, err := users.Me(ctx, ids["bob"])
	require.NoError(t, err)
	assert.Equal(t, "", me.Preferences.FavouriteGroupID)
}

func TestPreferences_UnknownUser(t *testing.T) {
	auth, invites, _, preferences, _ := setupPreferencesTest(t)
	ctx := context.Background()

	// users.json does not exist yet.
	_, err := preferences.SetPreferences(ctx, "nobody", service.UserPreferences{})
	assert.ErrorIs(t, err, service.ErrUserNotFound)

	registerUsers(t, auth, invites, "alice")

	_, err = preferences.SetPreferences(ctx, "nobody", service.UserPreferences{})
	assert.ErrorIs(t, err, service.ErrUserNotFound)
}
