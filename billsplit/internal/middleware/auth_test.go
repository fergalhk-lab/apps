// internal/middleware/auth_test.go
package middleware_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/middleware"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

func setupAuth(t *testing.T) (*service.AuthService, service.Session) {
	t.Helper()
	st := testutil.NewTestStore(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "test-secret", 24*time.Hour, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	code, err := invites.GenerateInvite(context.Background(), false)
	require.NoError(t, err)
	sess, err := auth.RegisterWithGoogle(context.Background(), "alice", "alice", code)
	require.NoError(t, err)
	return auth, sess
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

func TestRequireAuth_ValidCookie_Passes(t *testing.T) {
	auth, sess := setupAuth(t)
	handler := middleware.RequireAuth(auth, okHandler())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: sess.Token})
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestRequireAuth_ValidCookie_SetsUserIDInContext(t *testing.T) {
	auth, sess := setupAuth(t)
	var gotUserID string
	handler := middleware.RequireAuth(auth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID = middleware.UserIDFromCtx(r)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: sess.Token})
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, sess.Claims.UserID, gotUserID)
}

func TestRequireAuth_NoCookie_Returns401(t *testing.T) {
	auth, _ := setupAuth(t)
	handler := middleware.RequireAuth(auth, okHandler())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestRequireAuth_InvalidTokenInCookie_Returns401(t *testing.T) {
	auth, _ := setupAuth(t)
	handler := middleware.RequireAuth(auth, okHandler())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: "not-a-valid-jwt"})
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestRequireAuth_BearerHeader_Returns401(t *testing.T) {
	// Bearer tokens must no longer be accepted — cookie only.
	auth, sess := setupAuth(t)
	handler := middleware.RequireAuth(auth, okHandler())

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+sess.Token)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func servePermission(t *testing.T, auth *service.AuthService, check middleware.PermissionCheck, next http.Handler, token string) *httptest.ResponseRecorder {
	t.Helper()
	handler := middleware.RequirePermission(auth, check, zaptest.NewLogger(t), next)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: token})
	}
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func TestRequirePermission_Allowed_Passes(t *testing.T) {
	auth, sess := setupAuth(t)
	var gotUserID string
	check := func(_ context.Context, userID string) (bool, error) {
		gotUserID = userID
		return true, nil
	}

	rr := servePermission(t, auth, check, okHandler(), sess.Token)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, sess.Claims.UserID, gotUserID)
}

func TestRequirePermission_Denied_Returns403(t *testing.T) {
	auth, sess := setupAuth(t)
	check := func(context.Context, string) (bool, error) { return false, nil }
	called := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })

	rr := servePermission(t, auth, check, next, sess.Token)

	assert.Equal(t, http.StatusForbidden, rr.Code)
	assert.JSONEq(t, `{"error":"permission denied"}`, rr.Body.String())
	assert.False(t, called)
}

func TestRequirePermission_CheckError_Returns500(t *testing.T) {
	auth, sess := setupAuth(t)
	check := func(context.Context, string) (bool, error) { return false, errors.New("boom") }
	called := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })

	rr := servePermission(t, auth, check, next, sess.Token)

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
	assert.JSONEq(t, `{"error":"permission check failed"}`, rr.Body.String())
	assert.False(t, called)
}

func TestRequirePermission_NoCookie_Returns401(t *testing.T) {
	auth, _ := setupAuth(t)
	called := false
	check := func(context.Context, string) (bool, error) {
		called = true
		return true, nil
	}

	rr := servePermission(t, auth, check, okHandler(), "")

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.False(t, called)
}
