// billsplit/internal/service/config_test.go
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

func setupConfigTest(t *testing.T) (*service.AuthService, *service.InviteService, *service.GroupService, *service.ConfigService) {
	t.Helper()
	st := newTestStore(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))
	config := service.NewConfigService(st, zaptest.NewLogger(t))
	return auth, invites, groups, config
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

func TestGetConfig_Default(t *testing.T) {
	auth, invites, _, config := setupConfigTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice")

	cfg, err := config.GetConfig(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, "", cfg.FavouriteGroupID)
}

func TestSetConfig_SetsAndClears(t *testing.T) {
	auth, invites, groups, config := setupConfigTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice")
	id, err := groups.CreateGroup(ctx, ids["alice"], "Trip", "EUR", []string{})
	require.NoError(t, err)

	got, err := config.SetConfig(ctx, ids["alice"], service.UserConfig{FavouriteGroupID: id})
	require.NoError(t, err)
	assert.Equal(t, id, got.FavouriteGroupID)
	cfg, err := config.GetConfig(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, id, cfg.FavouriteGroupID)

	_, err = config.SetConfig(ctx, ids["alice"], service.UserConfig{})
	require.NoError(t, err)
	cfg, err = config.GetConfig(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, "", cfg.FavouriteGroupID)
}

func TestSetConfig_NotMember(t *testing.T) {
	auth, invites, groups, config := setupConfigTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice", "bob")
	bobsGroupID, err := groups.CreateGroup(ctx, ids["bob"], "Trip", "EUR", []string{})
	require.NoError(t, err)

	_, err = config.SetConfig(ctx, ids["alice"], service.UserConfig{FavouriteGroupID: bobsGroupID})
	assert.ErrorIs(t, err, service.ErrNotGroupMember)
	cfg, err := config.GetConfig(ctx, ids["alice"])
	require.NoError(t, err)
	assert.Equal(t, "", cfg.FavouriteGroupID)
}

func TestSetConfig_PerUser(t *testing.T) {
	auth, invites, groups, config := setupConfigTest(t)
	ctx := context.Background()
	ids := registerUsers(t, auth, invites, "alice", "bob")
	id, err := groups.CreateGroup(ctx, ids["alice"], "Trip", "EUR", []string{ids["bob"]})
	require.NoError(t, err)

	_, err = config.SetConfig(ctx, ids["alice"], service.UserConfig{FavouriteGroupID: id})
	require.NoError(t, err)
	cfg, err := config.GetConfig(ctx, ids["bob"])
	require.NoError(t, err)
	assert.Equal(t, "", cfg.FavouriteGroupID)
}

func TestConfig_UnknownUser(t *testing.T) {
	auth, invites, _, config := setupConfigTest(t)
	ctx := context.Background()

	// users.json does not exist yet.
	_, err := config.GetConfig(ctx, "nobody")
	assert.ErrorIs(t, err, service.ErrUserNotFound)
	_, err = config.SetConfig(ctx, "nobody", service.UserConfig{})
	assert.ErrorIs(t, err, service.ErrUserNotFound)

	registerUsers(t, auth, invites, "alice")

	_, err = config.GetConfig(ctx, "nobody")
	assert.ErrorIs(t, err, service.ErrUserNotFound)
	_, err = config.SetConfig(ctx, "nobody", service.UserConfig{})
	assert.ErrorIs(t, err, service.ErrUserNotFound)
}
