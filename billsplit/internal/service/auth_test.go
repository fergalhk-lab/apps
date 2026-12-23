// billsplit/internal/service/auth_test.go
package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

const testJWTSecret = "test-secret"

func newAuthAndInviteServices(t *testing.T) (*service.AuthService, *service.InviteService) {
	t.Helper()
	return newAuthAndInviteServicesWithExpiry(t, testAuthExpiry)
}

func newAuthAndInviteServicesWithExpiry(t *testing.T, expiry time.Duration) (*service.AuthService, *service.InviteService) {
	t.Helper()
	st := newTestStore(t)
	return service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), testJWTSecret, expiry, zaptest.NewLogger(t)), service.NewInviteService(st, zaptest.NewLogger(t))
}

// registerUser is a test helper: generates an invite then registers the user.
func registerUser(t *testing.T, auth *service.AuthService, invites *service.InviteService, username string) service.Session {
	t.Helper()
	sess, err := auth.RegisterWithGoogle(context.Background(), username, username, newInvite(t, invites, false))
	require.NoError(t, err, "register %s: %v", username, err)
	return sess
}

func TestRegisterWithGoogle_TokenExpiryTracksConfiguredDuration(t *testing.T) {
	const expiry = 720 * time.Hour
	auth, invites := newAuthAndInviteServicesWithExpiry(t, expiry)
	issuedAt := time.Now()
	sess, err := auth.RegisterWithGoogle(context.Background(), "alice", "alice", newInvite(t, invites, false))
	require.NoError(t, err, "register: %v", err)

	assert.Equal(t, expiry, sess.ExpiresIn,
		"session should report the configured expiry")

	parsed, err := jwt.Parse(sess.Token, func(*jwt.Token) (interface{}, error) {
		return []byte(testJWTSecret), nil
	})
	require.NoError(t, err, "parse token: %v", err)
	exp, err := parsed.Claims.GetExpirationTime()
	require.NoError(t, err, "read exp claim: %v", err)

	assert.WithinDuration(t, issuedAt.Add(expiry), exp.Time, time.Minute,
		"token exp should track the configured expiry, not a fixed 24h")
	assert.WithinDuration(t, issuedAt.Add(sess.ExpiresIn), exp.Time, time.Minute,
		"reported ExpiresIn should match the exp claim actually stamped into the token")
}

func TestVerifyToken(t *testing.T) {
	auth, invites := newAuthAndInviteServices(t)
	sess := registerUser(t, auth, invites, "alice")
	claims, err := auth.VerifyToken(sess.Token)
	require.NoError(t, err, "verify: %v", err)
	assert.Equal(t, "alice", claims.Username)
}

func TestListUsers_ReturnsAllUsers(t *testing.T) {
	auth, invites := newAuthAndInviteServices(t)
	alice := registerUser(t, auth, invites, "alice")
	bob := registerUser(t, auth, invites, "bob")

	users, err := auth.ListUsers(context.Background())
	require.NoError(t, err, "list users: %v", err)
	require.Len(t, users, 2, "want 2 users, got %d", len(users))
	byUsername := make(map[string]domain.UserSummary)
	for _, u := range users {
		byUsername[u.Username] = u
	}
	for name, sess := range map[string]service.Session{"alice": alice, "bob": bob} {
		require.Contains(t, byUsername, name)
		assert.Equal(t, sess.Claims.UserID, byUsername[name].ID, "%s ID", name)
	}
}

func TestListUsers_AdminFlagPreserved(t *testing.T) {
	auth, invites := newAuthAndInviteServices(t)
	registerUser(t, auth, invites, "alice") // non-admin

	_, err := auth.RegisterWithGoogle(context.Background(), "adminuser", "adminuser", newInvite(t, invites, true))
	require.NoError(t, err, "register adminuser: %v", err)

	users, err := auth.ListUsers(context.Background())
	require.NoError(t, err, "list users: %v", err)
	byUsername := make(map[string]domain.UserSummary)
	for _, u := range users {
		byUsername[u.Username] = u
	}
	_, aliceOk := byUsername["alice"]
	require.True(t, aliceOk, "alice not in list")
	assert.False(t, byUsername["alice"].IsAdmin, "alice should not be admin")
	assert.True(t, byUsername["adminuser"].IsAdmin, "adminuser should be admin")
}

func TestListUsers_EmptyWhenNoUsers(t *testing.T) {
	auth, _ := newAuthAndInviteServices(t)
	users, err := auth.ListUsers(context.Background())
	require.NoError(t, err, "list users: %v", err)
	require.Len(t, users, 0, "want 0 users, got %d", len(users))
}

func TestRegisterWithGoogle_AssignsUUIDUserID(t *testing.T) {
	auth, invites := newAuthAndInviteServices(t)
	sess := registerUser(t, auth, invites, "alice")

	_, err := uuid.Parse(sess.Claims.UserID)
	require.NoError(t, err)

	claims, err := auth.VerifyToken(sess.Token)
	require.NoError(t, err)
	assert.Equal(t, sess.Claims.UserID, claims.UserID)
	assert.Equal(t, "alice", claims.Username)

	// registerUser uses the username as the Google token.
	login, err := auth.LoginWithGoogle(context.Background(), "alice")
	require.NoError(t, err)
	assert.Equal(t, sess.Claims.UserID, login.Claims.UserID)
}

func TestVerifyToken_RejectsTokenWithoutSub(t *testing.T) {
	auth, _ := newAuthAndInviteServices(t)
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"username": "alice", "exp": time.Now().Add(time.Hour).Unix(),
	})
	signed, err := tok.SignedString([]byte(testJWTSecret))
	require.NoError(t, err)

	_, err = auth.VerifyToken(signed)
	require.Error(t, err)
}

func newGoogleAuth(t *testing.T) (*service.AuthService, *service.InviteService, *testutil.FakeGoogleVerifier, store.Store) {
	t.Helper()
	st := newTestStore(t)
	fake := testutil.NewFakeGoogleVerifier()
	auth := service.NewAuthService(st, fake, testJWTSecret, testAuthExpiry, zaptest.NewLogger(t))
	return auth, service.NewInviteService(st, zaptest.NewLogger(t)), fake, st
}

func newInvite(t *testing.T, invites *service.InviteService, admin bool) string {
	t.Helper()
	code, err := invites.GenerateInvite(context.Background(), admin)
	require.NoError(t, err)
	return code
}

// storedUser returns the user with the given ID as ListUsers reports it.
func storedUser(t *testing.T, auth *service.AuthService, userID string) domain.UserSummary {
	t.Helper()
	users, err := auth.ListUsers(context.Background())
	require.NoError(t, err)
	for _, u := range users {
		if u.ID == userID {
			return u
		}
	}
	require.FailNow(t, "user not in ListUsers", "id %s", userID)
	return domain.UserSummary{}
}

func TestRegisterWithGoogle_CreatesUserAndSignsIn(t *testing.T) {
	auth, invites, _, _ := newGoogleAuth(t)
	ctx := context.Background()
	sess, err := auth.RegisterWithGoogle(ctx, "alice", "alice", newInvite(t, invites, false))
	require.NoError(t, err)
	assert.Equal(t, "alice", sess.Claims.Username)
	assert.NotEmpty(t, sess.Token)
	assert.False(t, storedUser(t, auth, sess.Claims.UserID).IsAdmin)

	sess, err = auth.LoginWithGoogle(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, "alice", sess.Claims.Username)
}

func TestRegisterWithGoogle_AdminInvite(t *testing.T) {
	auth, invites, _, _ := newGoogleAuth(t)
	sess, err := auth.RegisterWithGoogle(context.Background(), "alice", "alice", newInvite(t, invites, true))
	require.NoError(t, err)
	assert.True(t, storedUser(t, auth, sess.Claims.UserID).IsAdmin)
}

func TestRegisterWithGoogle_InvalidInvite(t *testing.T) {
	auth, _, _, _ := newGoogleAuth(t)
	_, err := auth.RegisterWithGoogle(context.Background(), "alice", "alice", "bad-code")
	require.ErrorIs(t, err, service.ErrInvalidInvite)
}

func TestRegisterWithGoogle_InviteUsedOnce(t *testing.T) {
	auth, invites, _, _ := newGoogleAuth(t)
	ctx := context.Background()
	code := newInvite(t, invites, false)
	_, err := auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)
	_, err = auth.RegisterWithGoogle(ctx, "bob", "bob", code)
	require.ErrorIs(t, err, service.ErrInvalidInvite)
}

func TestRegisterWithGoogle_UsernameTaken(t *testing.T) {
	auth, invites, _, _ := newGoogleAuth(t)
	ctx := context.Background()
	_, err := auth.RegisterWithGoogle(ctx, "alice", "alice", newInvite(t, invites, false))
	require.NoError(t, err)
	_, err = auth.RegisterWithGoogle(ctx, "bob", "alice", newInvite(t, invites, false))
	require.ErrorIs(t, err, service.ErrUsernameTaken)
}

func TestRegisterWithGoogle_GoogleAccountTaken(t *testing.T) {
	auth, invites, _, _ := newGoogleAuth(t)
	ctx := context.Background()
	_, err := auth.RegisterWithGoogle(ctx, "alice", "alice", newInvite(t, invites, false))
	require.NoError(t, err)
	_, err = auth.RegisterWithGoogle(ctx, "alice", "alice2", newInvite(t, invites, false))
	require.ErrorIs(t, err, service.ErrGoogleAccountTaken)
}

func TestRegisterWithGoogle_EmptyUsername(t *testing.T) {
	auth, invites, _, _ := newGoogleAuth(t)
	for _, name := range []string{"", "   "} {
		_, err := auth.RegisterWithGoogle(context.Background(), "alice", name, newInvite(t, invites, false))
		require.ErrorIs(t, err, service.ErrInvalidUsername, "username %q", name)
	}
}

func TestRegisterWithGoogle_InvalidToken(t *testing.T) {
	auth, invites, _, _ := newGoogleAuth(t)
	_, err := auth.RegisterWithGoogle(context.Background(), "invalid", "alice", newInvite(t, invites, false))
	require.ErrorIs(t, err, service.ErrInvalidToken)
}

func TestLoginWithGoogle_NotRegistered(t *testing.T) {
	auth, _, _, _ := newGoogleAuth(t)
	_, err := auth.LoginWithGoogle(context.Background(), "alice")
	require.ErrorIs(t, err, service.ErrNotRegistered)
}

func TestLoginWithGoogle_InvalidToken(t *testing.T) {
	auth, _, _, _ := newGoogleAuth(t)
	_, err := auth.LoginWithGoogle(context.Background(), "invalid")
	require.ErrorIs(t, err, service.ErrInvalidToken)
}

func TestGoogle_EmptySubIsInvalidToken(t *testing.T) {
	auth, invites, fake, _ := newGoogleAuth(t)
	ctx := context.Background()
	fake.Set("t", service.GoogleIdentity{Sub: ""})

	_, err := auth.LoginWithGoogle(ctx, "t")
	require.ErrorIs(t, err, service.ErrInvalidToken)
	_, err = auth.RegisterWithGoogle(ctx, "t", "carol", newInvite(t, invites, false))
	require.ErrorIs(t, err, service.ErrInvalidToken)
}

func TestLoginWithGoogle_UserWithoutIDFails(t *testing.T) {
	auth, _ := newAuthAndInviteServices(t)
	ctx := context.Background()
	require.NoError(t, auth.Store().ForceWriteObject(ctx, "users.json",
		[]byte(`{"users":[{"username":"alice","googleSub":"sub-alice"}]}`)))

	_, err := auth.LoginWithGoogle(ctx, "alice")

	require.ErrorIs(t, err, service.ErrUserNotMigrated)
}
