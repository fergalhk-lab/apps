// billsplit/internal/service/authz_test.go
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

func TestAuthZInvite(t *testing.T) {
	st := newTestStore(t)
	logger := zaptest.NewLogger(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, logger)
	invites := service.NewInviteService(st, logger)
	users := service.NewUserService(st, logger)
	authz := service.NewAuthZService(st)
	ctx := context.Background()

	code, err := invites.GenerateInvite(ctx, true)
	require.NoError(t, err)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)
	ids := registerUsers(t, auth, invites, "bob", "carol")
	_, err = users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{Invite: new(true)})
	require.NoError(t, err)

	for _, tc := range []struct {
		name   string
		userID string
		want   bool
	}{
		{"admin without the permission", alice.Claims.UserID, true},
		{"user with the permission", ids["bob"], true},
		{"user without the permission", ids["carol"], false},
		{"unknown user", "no-such-id", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := authz.Invite(ctx, tc.userID)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestAuthZInvite_EmptyStore(t *testing.T) {
	authz := service.NewAuthZService(newTestStore(t))

	got, err := authz.Invite(context.Background(), "x")
	require.NoError(t, err)
	assert.False(t, got)
}

func TestAuthZInvite_RecordWithoutPermissionsField(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	require.NoError(t, st.ForceWriteObject(ctx, "users.json",
		[]byte(`{"users":[{"id":"u1","username":"old","groupIds":[],"isAdmin":false}],"invites":[]}`)))
	authz := service.NewAuthZService(st)

	got, err := authz.Invite(ctx, "u1")
	require.NoError(t, err)
	assert.False(t, got)
}

func TestAuthZInvite_CorruptData(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	require.NoError(t, st.ForceWriteObject(ctx, "users.json", []byte(`{`)))
	authz := service.NewAuthZService(st)

	_, err := authz.Invite(ctx, "u1")
	require.Error(t, err)
}

func TestAuthZManageUsers(t *testing.T) {
	st := newTestStore(t)
	logger := zaptest.NewLogger(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, logger)
	invites := service.NewInviteService(st, logger)
	users := service.NewUserService(st, logger)
	authz := service.NewAuthZService(st)
	ctx := context.Background()

	code, err := invites.GenerateInvite(ctx, true)
	require.NoError(t, err)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)
	ids := registerUsers(t, auth, invites, "bob", "carol")
	_, err = users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{Invite: new(true)})
	require.NoError(t, err)

	for _, tc := range []struct {
		name   string
		userID string
		want   bool
	}{
		{"admin", alice.Claims.UserID, true},
		{"non-admin", ids["carol"], false},
		{"non-admin with the invite permission", ids["bob"], false},
		{"unknown user", "no-such-id", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := authz.ManageUsers(ctx, tc.userID)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestAuthZManageUsers_EmptyStore(t *testing.T) {
	authz := service.NewAuthZService(newTestStore(t))

	got, err := authz.ManageUsers(context.Background(), "x")
	require.NoError(t, err)
	assert.False(t, got)
}

func TestAuthZManageUsers_CorruptData(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	require.NoError(t, st.ForceWriteObject(ctx, "users.json", []byte(`{`)))
	authz := service.NewAuthZService(st)

	_, err := authz.ManageUsers(ctx, "u1")
	require.Error(t, err)
}

func TestAuthZManageFXAndGroups(t *testing.T) {
	st := newTestStore(t)
	logger := zaptest.NewLogger(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, logger)
	invites := service.NewInviteService(st, logger)
	users := service.NewUserService(st, logger)
	authz := service.NewAuthZService(st)
	ctx := context.Background()

	code, err := invites.GenerateInvite(ctx, true)
	require.NoError(t, err)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)
	ids := registerUsers(t, auth, invites, "bob", "carol")
	_, err = users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{Invite: new(true)})
	require.NoError(t, err)

	for _, check := range []struct {
		name string
		fn   func(context.Context, string) (bool, error)
	}{
		{"ManageFX", authz.ManageFX},
		{"ManageGroups", authz.ManageGroups},
	} {
		for _, tc := range []struct {
			name   string
			userID string
			want   bool
		}{
			{"admin", alice.Claims.UserID, true},
			{"user with the invite permission", ids["bob"], false},
			{"user without permissions", ids["carol"], false},
			{"unknown user", "no-such-id", false},
		} {
			t.Run(check.name+"/"+tc.name, func(t *testing.T) {
				got, err := check.fn(ctx, tc.userID)
				require.NoError(t, err)
				assert.Equal(t, tc.want, got)
			})
		}
	}
}

func TestAuthZManageFXPermission(t *testing.T) {
	st := newTestStore(t)
	logger := zaptest.NewLogger(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, logger)
	invites := service.NewInviteService(st, logger)
	users := service.NewUserService(st, logger)
	authz := service.NewAuthZService(st)
	ctx := context.Background()

	code, err := invites.GenerateInvite(ctx, true)
	require.NoError(t, err)
	_, err = auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)
	ids := registerUsers(t, auth, invites, "bob", "carol")
	_, err = users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{ManageFX: new(true)})
	require.NoError(t, err)
	_, err = users.SetPermissions(ctx, ids["carol"], domain.PermissionsPatch{Invite: new(true)})
	require.NoError(t, err)

	// bob: only ManageFX
	for name, fn := range map[string]func(context.Context, string) (bool, error){
		"Invite": authz.Invite, "ManageUsers": authz.ManageUsers,
		"SetAdmin": authz.SetAdmin, "ManageGroups": authz.ManageGroups,
	} {
		got, err := fn(ctx, ids["bob"])
		require.NoError(t, err)
		assert.False(t, got, name)
	}
	got, err := authz.ManageFX(ctx, ids["bob"])
	require.NoError(t, err)
	assert.True(t, got)
	// carol: Invite does not grant ManageFX
	got, err = authz.ManageFX(ctx, ids["carol"])
	require.NoError(t, err)
	assert.False(t, got)
}

func TestAuthZManageFX_EmptyStore(t *testing.T) {
	authz := service.NewAuthZService(newTestStore(t))

	got, err := authz.ManageFX(context.Background(), "x")
	require.NoError(t, err)
	assert.False(t, got)
}

func TestAuthZAccessGroup(t *testing.T) {
	st := newTestStore(t)
	logger := zaptest.NewLogger(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, logger)
	invites := service.NewInviteService(st, logger)
	groups := service.NewGroupService(st, logger)
	authz := service.NewAuthZService(st)
	ctx := context.Background()

	code, err := invites.GenerateInvite(ctx, true)
	require.NoError(t, err)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)
	ids := registerUsers(t, auth, invites, "bob", "carol", "dave")
	g, err := groups.CreateGroup(ctx, ids["bob"], "Trip", "EUR", []string{ids["carol"], ids["dave"]})
	require.NoError(t, err)
	require.NoError(t, groups.LeaveGroup(ctx, g, ids["dave"]))

	for _, tc := range []struct {
		name    string
		userID  string
		groupID string
		want    bool
	}{
		{"admin who is not a member", alice.Claims.UserID, g, true},
		{"admin and unknown group", alice.Claims.UserID, "no-such-group", true},
		{"member", ids["carol"], g, true},
		{"user who left", ids["dave"], g, false},
		{"member and a different group", ids["carol"], "no-such-group", false},
		{"unknown user", "no-such-id", g, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := authz.AccessGroup(ctx, tc.userID, tc.groupID)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestAuthZAccessGroup_EmptyStore(t *testing.T) {
	authz := service.NewAuthZService(newTestStore(t))

	got, err := authz.AccessGroup(context.Background(), "x", "g")
	require.NoError(t, err)
	assert.False(t, got)
}

func TestAuthZAccessGroup_CorruptData(t *testing.T) {
	st := newTestStore(t)
	ctx := context.Background()
	require.NoError(t, st.ForceWriteObject(ctx, "users.json", []byte(`{`)))
	authz := service.NewAuthZService(st)

	_, err := authz.AccessGroup(ctx, "u1", "g")
	require.Error(t, err)
}

func TestAuthZSetAdmin(t *testing.T) {
	st := newTestStore(t)
	logger := zaptest.NewLogger(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "secret", testAuthExpiry, logger)
	invites := service.NewInviteService(st, logger)
	users := service.NewUserService(st, logger)
	authz := service.NewAuthZService(st)
	ctx := context.Background()

	code, err := invites.GenerateInvite(ctx, true)
	require.NoError(t, err)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)
	ids := registerUsers(t, auth, invites, "bob", "carol")
	_, err = users.SetPermissions(ctx, ids["bob"], domain.PermissionsPatch{Invite: new(true)})
	require.NoError(t, err)

	for _, tc := range []struct {
		name   string
		userID string
		want   bool
	}{
		{"admin", alice.Claims.UserID, true},
		{"non-admin", ids["carol"], false},
		{"non-admin with the invite permission", ids["bob"], false},
		{"unknown user", "no-such-id", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := authz.SetAdmin(ctx, tc.userID)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
