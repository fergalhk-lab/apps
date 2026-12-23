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

func setupPreferencesTest(t *testing.T) (*service.AuthService, *service.InviteService, *service.GroupService, *service.PreferencesService) {
	t.Helper()
	st := newTestStore(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	preferences := service.NewPreferencesService(st, zaptest.NewLogger(t))
	return auth, invites, groups, preferences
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

func TestGetPreferences_Default(t *testing.T) {
	auth, invites, _, preferences := setupPreferencesTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice")

	prefs, err := preferences.GetPreferences(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, "", prefs.FavouriteGroupID)
}

func TestSetPreferences_SetsAndClears(t *testing.T) {
	auth, invites, groups, preferences := setupPreferencesTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice")
	id, err := groups.CreateGroup(ctx, ids["alice"], "Trip", "EUR", []string{})
	require.NoError(t, err)

	got, err := preferences.SetPreferences(ctx, ids["alice"], service.UserPreferences{FavouriteGroupID: id})
	require.NoError(t, err)
	assert.Equal(t, id, got.FavouriteGroupID)
	prefs, err := preferences.GetPreferences(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, id, prefs.FavouriteGroupID)

	_, err = preferences.SetPreferences(ctx, ids["alice"], service.UserPreferences{})
	require.NoError(t, err)
	prefs, err = preferences.GetPreferences(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, "", prefs.FavouriteGroupID)
}

func TestSetPreferences_NotMember(t *testing.T) {
	auth, invites, groups, preferences := setupPreferencesTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice", "bob")
	bobsGroupID, err := groups.CreateGroup(ctx, ids["bob"], "Trip", "EUR", []string{})
	require.NoError(t, err)

	_, err = preferences.SetPreferences(ctx, ids["alice"], service.UserPreferences{FavouriteGroupID: bobsGroupID})
	assert.ErrorIs(t, err, service.ErrNotGroupMember)
	prefs, err := preferences.GetPreferences(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, "", prefs.FavouriteGroupID)
}

func TestSetPreferences_PerUser(t *testing.T) {
	auth, invites, groups, preferences := setupPreferencesTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice", "bob")
	id, err := groups.CreateGroup(ctx, ids["alice"], "Trip", "EUR", []string{ids["bob"]})
	require.NoError(t, err)

	_, err = preferences.SetPreferences(ctx, ids["alice"], service.UserPreferences{FavouriteGroupID: id})
	require.NoError(t, err)
	prefs, err := preferences.GetPreferences(ctx, ids["bob"])
	require.NoError(t, err)
	assert.Equal(t, "", prefs.FavouriteGroupID)
}

func TestPreferences_UnknownUser(t *testing.T) {
	auth, invites, _, preferences := setupPreferencesTest(t)
	ctx := context.Background()

	// users.json does not exist yet.
	_, err := preferences.GetPreferences(ctx, "nobody")
	assert.ErrorIs(t, err, service.ErrUserNotFound)
	_, err = preferences.SetPreferences(ctx, "nobody", service.UserPreferences{})
	assert.ErrorIs(t, err, service.ErrUserNotFound)

	registerUsers(t, auth, invites, "alice")

	_, err = preferences.GetPreferences(ctx, "nobody")
	assert.ErrorIs(t, err, service.ErrUserNotFound)
	_, err = preferences.SetPreferences(ctx, "nobody", service.UserPreferences{})
	assert.ErrorIs(t, err, service.ErrUserNotFound)
}
