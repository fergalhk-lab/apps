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
		Capabilities: service.Capabilities{
			Invite:       true,
			ManageUsers:  true,
			SetAdmin:     true,
			ManageFX:     true,
			ManageGroups: true,
		},
		Preferences: service.UserPreferences{},
	}, me)
}

func TestMe_Capabilities(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	adminID := registerAdmin(t, s)
	ids := registerUsers(t, s.auth, s.invites, "bob", "carol")
	_, err := s.users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{Invite: new(true)})
	require.NoError(t, err)

	for _, tc := range []struct {
		name   string
		userID string
		want   service.Capabilities
	}{
		{"admin", adminID, service.Capabilities{Invite: true, ManageUsers: true, SetAdmin: true, ManageFX: true, ManageGroups: true}},
		{"user with the invite permission", ids["bob"], service.Capabilities{Invite: true}},
		{"user without permissions", ids["carol"], service.Capabilities{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			me, err := s.users.Me(ctx, tc.userID)
			require.NoError(t, err)
			assert.Equal(t, tc.want, me.Capabilities)
		})
	}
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

func TestSetPermissions_PatchKeepsOtherFlag(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	ids := registerUsers(t, s.auth, s.invites, "bob")
	_, err := s.users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{ManageFX: new(true)})
	require.NoError(t, err)

	got, err := s.users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{Invite: new(true)})
	require.NoError(t, err)
	assert.Equal(t, domain.Permissions{Invite: true, ManageFX: true}, got)
	me, err := s.users.Me(ctx, ids["bob"])
	require.NoError(t, err)
	assert.Equal(t, domain.Permissions{Invite: true, ManageFX: true}, me.Permissions)
}

func TestSetPermissions_FalseClearsOnlyThatFlag(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	ids := registerUsers(t, s.auth, s.invites, "bob")
	got, err := s.users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{Invite: new(true), ManageFX: new(true)})
	require.NoError(t, err)
	assert.Equal(t, domain.Permissions{Invite: true, ManageFX: true}, got)

	got, err = s.users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{Invite: new(false)})
	require.NoError(t, err)
	assert.Equal(t, domain.Permissions{ManageFX: true}, got)
	me, err := s.users.Me(ctx, ids["bob"])
	require.NoError(t, err)
	assert.Equal(t, domain.Permissions{ManageFX: true}, me.Permissions)
}

func TestSetPermissions_KeepsOtherFields(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	ids := registerUsers(t, s.auth, s.invites, "alice", "bob")
	groupID, err := s.groups.CreateGroup(ctx, ids["bob"], "Trip", "EUR", []string{})
	require.NoError(t, err)
	_, err = s.preferences.SetPreferences(ctx, ids["bob"], service.UserPreferences{FavouriteGroupID: groupID})
	require.NoError(t, err)

	_, err = s.users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{Invite: new(true)})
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
	_, err := s.users.SetPermissions(ctx, "nobody", domain.PermissionsPatch{Invite: new(true)})
	require.ErrorIs(t, err, service.ErrUserNotFound)

	registerUsers(t, s.auth, s.invites, "alice")

	_, err = s.users.SetPermissions(ctx, "nobody", domain.PermissionsPatch{Invite: new(true)})
	require.ErrorIs(t, err, service.ErrUserNotFound)
}

func TestListUsers_IncludesPermissions(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	ids := registerUsers(t, s.auth, s.invites, "alice", "bob")
	_, err := s.users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{Invite: new(true)})
	require.NoError(t, err)

	summaries, err := s.auth.ListUsers(ctx)
	require.NoError(t, err)
	invite := make(map[string]bool, len(summaries))
	for _, u := range summaries {
		invite[u.Username] = u.Permissions.Invite
	}
	assert.Equal(t, map[string]bool{"alice": false, "bob": true}, invite)
}

// registerAdmin registers an admin user and returns their ID.
func registerAdmin(t *testing.T, s usersTest) string {
	t.Helper()
	ctx := context.Background()
	code, err := s.invites.GenerateInvite(ctx, true)
	require.NoError(t, err)
	session, err := s.auth.RegisterWithGoogle(ctx, "admin", "admin", code)
	require.NoError(t, err)
	return session.Claims.UserID
}

func TestSetAdmin_GrantsAndRemoves(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	adminID := registerAdmin(t, s)
	ids := registerUsers(t, s.auth, s.invites, "bob")

	require.NoError(t, s.users.SetAdmin(ctx, adminID, ids["bob"], true))
	me, err := s.users.Me(ctx, ids["bob"])
	require.NoError(t, err)
	assert.True(t, me.IsAdmin)

	require.NoError(t, s.users.SetAdmin(ctx, adminID, ids["bob"], false))
	me, err = s.users.Me(ctx, ids["bob"])
	require.NoError(t, err)
	assert.False(t, me.IsAdmin)
}

func TestSetAdmin_RejectsSelfChange(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	adminID := registerAdmin(t, s)

	require.ErrorIs(t, s.users.SetAdmin(ctx, adminID, adminID, false), service.ErrSelfAdminChange)
	require.ErrorIs(t, s.users.SetAdmin(ctx, adminID, adminID, true), service.ErrSelfAdminChange)

	me, err := s.users.Me(ctx, adminID)
	require.NoError(t, err)
	assert.True(t, me.IsAdmin)
}

func TestSetAdmin_ActorNotAdmin(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	registerAdmin(t, s)
	ids := registerUsers(t, s.auth, s.invites, "bob", "carol")

	require.ErrorIs(t, s.users.SetAdmin(ctx, ids["bob"], ids["carol"], true), service.ErrNotAdmin)
	require.ErrorIs(t, s.users.SetAdmin(ctx, "no-such-id", ids["carol"], true), service.ErrNotAdmin)

	me, err := s.users.Me(ctx, ids["carol"])
	require.NoError(t, err)
	assert.False(t, me.IsAdmin)
}

func TestSetAdmin_UnknownTarget(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	adminID := registerAdmin(t, s)

	require.ErrorIs(t, s.users.SetAdmin(ctx, adminID, "nobody", true), service.ErrUserNotFound)
}

func TestSetAdmin_KeepsPermissions(t *testing.T) {
	s := setupUsersTest(t)
	ctx := context.Background()
	adminID := registerAdmin(t, s)
	ids := registerUsers(t, s.auth, s.invites, "bob", "carol")
	_, err := s.users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{Invite: new(true)})
	require.NoError(t, err)

	for _, tc := range []struct {
		username   string
		wantInvite bool
	}{
		{"bob", true},
		{"carol", false},
	} {
		require.NoError(t, s.users.SetAdmin(ctx, adminID, ids[tc.username], true))
		require.NoError(t, s.users.SetAdmin(ctx, adminID, ids[tc.username], false))

		me, err := s.users.Me(ctx, ids[tc.username])
		require.NoError(t, err)
		assert.Equal(t, tc.wantInvite, me.Permissions.Invite)
	}
}

// Two admins remove the role from each other at the same time. Only one removal
// must succeed, so that one admin remains.
func TestSetAdmin_CrossedRemovalKeepsOneAdmin(t *testing.T) {
	st := testutil.NewTestStore(t)
	logger := zaptest.NewLogger(t)
	s := usersTest{
		auth:    service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, logger),
		invites: service.NewInviteService(st, logger),
		users:   service.NewUserService(st, logger),
	}
	ctx := context.Background()
	aliceID := registerAdmin(t, s)
	bobID := registerUsers(t, s.auth, s.invites, "bob")["bob"]
	require.NoError(t, s.users.SetAdmin(ctx, aliceID, bobID, true))

	// Bob removes the role of Alice between the read and the write of the call
	// under test. The write then fails with a conflict.
	racing := service.NewUserService(&beforeFirstWriteStore{Store: st, hook: func() {
		require.NoError(t, s.users.SetAdmin(ctx, bobID, aliceID, false))
	}}, logger)

	require.ErrorIs(t, racing.SetAdmin(ctx, aliceID, bobID, false), service.ErrNotAdmin)

	alice, err := s.users.Me(ctx, aliceID)
	require.NoError(t, err)
	assert.False(t, alice.IsAdmin)
	bob, err := s.users.Me(ctx, bobID)
	require.NoError(t, err)
	assert.True(t, bob.IsAdmin)
}
