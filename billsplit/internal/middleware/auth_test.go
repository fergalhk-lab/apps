// internal/middleware/auth_test.go
package middleware_test

import (
	"context"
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

func TestRequireAuth_ValidCookie_SetsUsernameInContext(t *testing.T) {
	auth, sess := setupAuth(t)
	var gotUserID, gotUsername string
	handler := middleware.RequireAuth(auth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID = middleware.UserIDFromCtx(r)
		gotUsername = middleware.UsernameFromCtx(r)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: sess.Token})
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, sess.Claims.UserID, gotUserID)
	assert.Equal(t, "alice", gotUsername)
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
