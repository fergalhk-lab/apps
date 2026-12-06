// billsplit/internal/service/auth_test.go
package service_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/golang-jwt/jwt/v5"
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
func registerUser(t *testing.T, auth *service.AuthService, invites *service.InviteService, username, password string) {
	t.Helper()
	code, err := invites.GenerateInvite(context.Background(), false)
	require.NoError(t, err, "generate invite: %v", err)
	err = auth.Register(context.Background(), username, password, code)
	require.NoError(t, err, "register %s: %v", username, err)
}

func TestRegister_Success(t *testing.T) {
	auth, invites := newAuthAndInviteServices(t)
	registerUser(t, auth, invites, "alice", "password123") // no error = pass
}

func TestRegister_InvalidCode(t *testing.T) {
	auth, _ := newAuthAndInviteServices(t)
	err := auth.Register(context.Background(), "alice", "password123", "bad-code")
	require.Error(t, err, "expected error for invalid invite code")
}

func TestLogin_Success(t *testing.T) {
	auth, invites := newAuthAndInviteServices(t)
	registerUser(t, auth, invites, "alice", "password123")
	sess, err := auth.Login(context.Background(), "alice", "password123")
	require.NoError(t, err, "login: %v", err)
	require.NotEmpty(t, sess.Token, "expected non-empty token")
}

func TestLogin_WrongPassword(t *testing.T) {
	auth, invites := newAuthAndInviteServices(t)
	registerUser(t, auth, invites, "alice", "password123")
	_, err := auth.Login(context.Background(), "alice", "wrong")
	require.Error(t, err, "expected error for wrong password")
}

func TestLogin_TokenExpiryTracksConfiguredDuration(t *testing.T) {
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
	registerUser(t, auth, invites, "alice", "password123")
	sess, _ := auth.Login(context.Background(), "alice", "password123")
	claims, err := auth.VerifyToken(sess.Token)
	require.NoError(t, err, "verify: %v", err)
	assert.Equal(t, "alice", claims.Username)
}

func TestListUsers_ReturnsAllUsers(t *testing.T) {
	auth, invites := newAuthAndInviteServices(t)
	registerUser(t, auth, invites, "alice", "password123")
	registerUser(t, auth, invites, "bob", "password123")

	users, err := auth.ListUsers(context.Background())
	require.NoError(t, err, "list users: %v", err)
	require.Len(t, users, 2, "want 2 users, got %d", len(users))
	byID := make(map[string]domain.UserSummary)
	for _, u := range users {
		byID[u.ID] = u
	}
	_, aliceOk := byID["alice"]
	assert.True(t, aliceOk, "alice not in list")
	_, bobOk := byID["bob"]
	assert.True(t, bobOk, "bob not in list")
}

func TestListUsers_AdminFlagPreserved(t *testing.T) {
	auth, invites := newAuthAndInviteServices(t)
	registerUser(t, auth, invites, "alice", "password123") // non-admin

	adminCode, err := invites.GenerateInvite(context.Background(), true)
	require.NoError(t, err, "generate admin invite: %v", err)
	err = auth.Register(context.Background(), "adminuser", "password123", adminCode)
	require.NoError(t, err, "register adminuser: %v", err)

	users, err := auth.ListUsers(context.Background())
	require.NoError(t, err, "list users: %v", err)
	byID := make(map[string]domain.UserSummary)
	for _, u := range users {
		byID[u.ID] = u
	}
	_, aliceOk := byID["alice"]
	require.True(t, aliceOk, "alice not in list")
	assert.False(t, byID["alice"].IsAdmin, "alice should not be admin")
	assert.True(t, byID["adminuser"].IsAdmin, "adminuser should be admin")
}

func TestListUsers_EmptyWhenNoUsers(t *testing.T) {
	auth, _ := newAuthAndInviteServices(t)
	users, err := auth.ListUsers(context.Background())
	require.NoError(t, err, "list users: %v", err)
	require.Len(t, users, 0, "want 0 users, got %d", len(users))
}

func newGoogleAuth(t *testing.T) (*service.AuthService, *service.InviteService, *testutil.FakeGoogleVerifier, store.Store) {
	t.Helper()
	st := newTestStore(t)
	fake := testutil.NewFakeGoogleVerifier()
	auth := service.NewAuthService(st, fake, testJWTSecret, testAuthExpiry, zaptest.NewLogger(t))
	return auth, service.NewInviteService(st, zaptest.NewLogger(t)), fake, st
}

// seedLegacyUsers writes users that have no Google identity, like the users
// that exist when this change is first deployed.
func seedLegacyUsers(t *testing.T, st store.Store, usernames ...string) {
	t.Helper()
	ud := domain.UsersData{Users: []domain.User{}, Invites: []domain.Invite{}}
	for _, u := range usernames {
		ud.Users = append(ud.Users, domain.User{Username: u, GroupIDs: []string{}})
	}
	data, err := json.Marshal(ud)
	require.NoError(t, err)
	require.NoError(t, st.ForceWriteObject(context.Background(), "users.json", data))
}

func newInvite(t *testing.T, invites *service.InviteService, admin bool) string {
	t.Helper()
	code, err := invites.GenerateInvite(context.Background(), admin)
	require.NoError(t, err)
	return code
}

func TestRegisterWithGoogle_CreatesUserAndSignsIn(t *testing.T) {
	auth, invites, _, _ := newGoogleAuth(t)
	ctx := context.Background()
	sess, err := auth.RegisterWithGoogle(ctx, "alice", "alice", newInvite(t, invites, false))
	require.NoError(t, err)
	assert.Equal(t, service.Claims{Username: "alice", IsAdmin: false}, sess.Claims)
	assert.NotEmpty(t, sess.Token)

	sess, err = auth.LoginWithGoogle(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, "alice", sess.Claims.Username)
}

func TestRegisterWithGoogle_AdminInvite(t *testing.T) {
	auth, invites, _, _ := newGoogleAuth(t)
	sess, err := auth.RegisterWithGoogle(context.Background(), "alice", "alice", newInvite(t, invites, true))
	require.NoError(t, err)
	assert.True(t, sess.Claims.IsAdmin)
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

func TestLoginWithGoogle_FirstSignInLinksByEmail(t *testing.T) {
	auth, _, fake, st := newGoogleAuth(t)
	ctx := context.Background()
	seedLegacyUsers(t, st, "alice", "bob")
	require.NoError(t, auth.LinkGoogleEmail(ctx, "alice", "Alice@Gmail.com"))
	fake.Set("t", service.GoogleIdentity{Sub: "s1", Email: "alice@gmail.com", EmailVerified: true})

	sess, err := auth.LoginWithGoogle(ctx, "t")
	require.NoError(t, err)
	assert.Equal(t, "alice", sess.Claims.Username)
}

func TestLoginWithGoogle_StoresSubOnFirstSignIn(t *testing.T) {
	auth, _, fake, st := newGoogleAuth(t)
	ctx := context.Background()
	seedLegacyUsers(t, st, "alice")
	require.NoError(t, auth.LinkGoogleEmail(ctx, "alice", "alice@gmail.com"))
	fake.Set("t", service.GoogleIdentity{Sub: "s1", Email: "alice@gmail.com", EmailVerified: true})
	_, err := auth.LoginWithGoogle(ctx, "t")
	require.NoError(t, err)

	fake.Set("t2", service.GoogleIdentity{Sub: "s1", Email: "other@example.com", EmailVerified: true})
	sess, err := auth.LoginWithGoogle(ctx, "t2")
	require.NoError(t, err)
	assert.Equal(t, "alice", sess.Claims.Username)
}

func TestLoginWithGoogle_UnverifiedEmailDoesNotLink(t *testing.T) {
	auth, _, fake, st := newGoogleAuth(t)
	ctx := context.Background()
	seedLegacyUsers(t, st, "alice")
	require.NoError(t, auth.LinkGoogleEmail(ctx, "alice", "alice@gmail.com"))
	fake.Set("t", service.GoogleIdentity{Sub: "s1", Email: "alice@gmail.com", EmailVerified: false})
	_, err := auth.LoginWithGoogle(ctx, "t")
	require.ErrorIs(t, err, service.ErrNotRegistered)
}

func TestLoginWithGoogle_EmailIgnoredAfterSubSet(t *testing.T) {
	auth, _, fake, st := newGoogleAuth(t)
	ctx := context.Background()
	seedLegacyUsers(t, st, "alice")
	require.NoError(t, auth.LinkGoogleEmail(ctx, "alice", "alice@gmail.com"))
	fake.Set("t", service.GoogleIdentity{Sub: "s1", Email: "alice@gmail.com", EmailVerified: true})
	_, err := auth.LoginWithGoogle(ctx, "t")
	require.NoError(t, err)

	fake.Set("t2", service.GoogleIdentity{Sub: "s2", Email: "alice@gmail.com", EmailVerified: true})
	_, err = auth.LoginWithGoogle(ctx, "t2")
	require.ErrorIs(t, err, service.ErrNotRegistered)
}

func TestLinkGoogleEmail_UnknownUser(t *testing.T) {
	auth, _, _, _ := newGoogleAuth(t)
	err := auth.LinkGoogleEmail(context.Background(), "ghost", "g@example.com")
	require.ErrorIs(t, err, service.ErrUserNotFound)
}

func TestLinkGoogleEmail_AlreadyLinked(t *testing.T) {
	auth, invites, _, _ := newGoogleAuth(t)
	ctx := context.Background()
	_, err := auth.RegisterWithGoogle(ctx, "alice", "alice", newInvite(t, invites, false))
	require.NoError(t, err)
	err = auth.LinkGoogleEmail(ctx, "alice", "a@example.com")
	require.ErrorIs(t, err, service.ErrAlreadyLinked)
}

func TestLinkGoogleEmail_EmailOnOtherUser(t *testing.T) {
	auth, _, _, st := newGoogleAuth(t)
	ctx := context.Background()
	seedLegacyUsers(t, st, "alice", "bob")
	require.NoError(t, auth.LinkGoogleEmail(ctx, "bob", "x@example.com"))
	err := auth.LinkGoogleEmail(ctx, "alice", "X@example.com")
	require.ErrorIs(t, err, service.ErrEmailTaken)
}

func TestGoogle_EmptySubIsInvalidToken(t *testing.T) {
	auth, invites, fake, st := newGoogleAuth(t)
	ctx := context.Background()
	seedLegacyUsers(t, st, "alice", "bob")
	fake.Set("t", service.GoogleIdentity{Sub: ""})

	_, err := auth.LoginWithGoogle(ctx, "t")
	require.ErrorIs(t, err, service.ErrInvalidToken)
	_, err = auth.RegisterWithGoogle(ctx, "t", "carol", newInvite(t, invites, false))
	require.ErrorIs(t, err, service.ErrInvalidToken)
}

func TestLinkGoogleEmail_RelinkBeforeFirstSignIn(t *testing.T) {
	auth, _, fake, st := newGoogleAuth(t)
	ctx := context.Background()
	seedLegacyUsers(t, st, "alice")
	require.NoError(t, auth.LinkGoogleEmail(ctx, "alice", "wrong@example.com"))
	require.NoError(t, auth.LinkGoogleEmail(ctx, "alice", "right@example.com"))
	fake.Set("t", service.GoogleIdentity{Sub: "s1", Email: "right@example.com", EmailVerified: true})

	sess, err := auth.LoginWithGoogle(ctx, "t")
	require.NoError(t, err)
	assert.Equal(t, "alice", sess.Claims.Username)
}
