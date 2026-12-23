// internal/handler/auth_test.go
package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/fxrates"
	"github.com/fergalhk-lab/apps/billsplit/internal/handler"
	"github.com/fergalhk-lab/apps/billsplit/internal/middleware"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

// testAuthExpiry is deliberately not 24h so the cookie assertions prove the
// MaxAge tracks the configured expiry rather than a hardcoded value.
const testAuthExpiry = 720 * time.Hour

// newTestRouter registers alice and returns a router with secureCookie=false
// (httptest doesn't use HTTPS).
func newTestRouter(t *testing.T) http.Handler {
	r, _ := newTestRouterWithInvites(t)
	return r
}

func newTestRouterWithInvites(t *testing.T) (http.Handler, *service.InviteService) {
	t.Helper()
	svc := newTestServices(t, testutil.NewTestStore(t))
	code, err := svc.Invites.GenerateInvite(context.Background(), false)
	require.NoError(t, err)
	_, err = svc.Auth.RegisterWithGoogle(context.Background(), "alice", "alice", code)
	require.NoError(t, err)

	return handler.NewRouter(svc, zaptest.NewLogger(t), false, "test-client-id"), svc.Invites
}

// newTestServices returns the services backed by st.
func newTestServices(t *testing.T, st store.Store) handler.Services {
	t.Helper()
	return handler.Services{
		Auth:        service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "test-secret", testAuthExpiry, zaptest.NewLogger(t)),
		Groups:      service.NewGroupService(st, zaptest.NewLogger(t)),
		Expenses:    service.NewExpenseService(st, time.Hour, zaptest.NewLogger(t)),
		Settlements: service.NewSettlementService(st, zaptest.NewLogger(t)),
		Invites:     service.NewInviteService(st, zaptest.NewLogger(t)),
		AuthZ:       service.NewAuthZService(st, zaptest.NewLogger(t)),
		Users:       service.NewUserService(st, zaptest.NewLogger(t)),
		Preferences: service.NewPreferencesService(st, zaptest.NewLogger(t)),
		FXRates:     fxrates.NewCache(st, zaptest.NewLogger(t)),
	}
}

func sessionCookie(rr *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rr.Result().Cookies() {
		if c.Name == middleware.SessionCookieName {
			return c
		}
	}
	return nil
}

func postJSON(router http.Handler, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	return rr
}

func newInviteCode(t *testing.T, invites *service.InviteService) string {
	t.Helper()
	code, err := invites.GenerateInvite(context.Background(), false)
	require.NoError(t, err)
	return code
}

func registerBody(credential, username, code string) string {
	b, _ := json.Marshal(map[string]string{"credential": credential, "username": username, "inviteCode": code})
	return string(b)
}

func requireSessionResponse(t *testing.T, rr *httptest.ResponseRecorder, username string) {
	t.Helper()
	require.Equal(t, http.StatusOK, rr.Code)

	cookie := sessionCookie(rr)
	require.NotNil(t, cookie, "expected a session cookie in response")
	assert.True(t, cookie.HttpOnly, "session cookie must be HttpOnly")
	assert.NotEmpty(t, cookie.Value, "session cookie value must not be empty")
	assert.Equal(t, int(testAuthExpiry.Seconds()), cookie.MaxAge,
		"session cookie MaxAge should track the configured auth expiry")

	var resp map[string]interface{}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	id, ok := resp["id"].(string)
	require.True(t, ok, "response id must be a string")
	_, err := uuid.Parse(id)
	require.NoError(t, err)
	assert.Equal(t, username, resp["username"])
}

func TestAuthConfigHandler_ReturnsClientID(t *testing.T) {
	router := newTestRouter(t)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/auth/config", nil))

	require.Equal(t, http.StatusOK, rr.Code)
	var resp map[string]interface{}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	assert.Equal(t, "test-client-id", resp["googleClientId"])
}

func TestGoogleLoginHandler_SetsCookieAndReturnsIdentity(t *testing.T) {
	rr := postJSON(newTestRouter(t), "/api/auth/google", `{"credential":"alice"}`)
	requireSessionResponse(t, rr, "alice")
}

func TestGoogleLoginHandler_NotRegistered(t *testing.T) {
	rr := postJSON(newTestRouter(t), "/api/auth/google", `{"credential":"carol"}`)

	assert.Equal(t, http.StatusForbidden, rr.Code)
	var resp map[string]interface{}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	assert.Equal(t, "account not registered", resp["error"])
	assert.Nil(t, sessionCookie(rr))
}

func TestGoogleLoginHandler_InvalidToken(t *testing.T) {
	rr := postJSON(newTestRouter(t), "/api/auth/google", `{"credential":"invalid"}`)
	assert.Equal(t, http.StatusUnauthorized, rr.Code)
	assert.Nil(t, sessionCookie(rr))
}

func TestRegisterHandler_SetsCookie(t *testing.T) {
	router, invites := newTestRouterWithInvites(t)
	rr := postJSON(router, "/api/auth/register", registerBody("bob", "bob", newInviteCode(t, invites)))
	requireSessionResponse(t, rr, "bob")
}

func TestRegisterHandler_InvalidInvite(t *testing.T) {
	rr := postJSON(newTestRouter(t), "/api/auth/register", registerBody("bob", "bob", "bad-code"))
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Nil(t, sessionCookie(rr))
}

func TestRegisterHandler_UsernameTaken(t *testing.T) {
	router, invites := newTestRouterWithInvites(t)
	rr := postJSON(router, "/api/auth/register", registerBody("bob", "alice", newInviteCode(t, invites)))
	assert.Equal(t, http.StatusConflict, rr.Code)
}

func TestRegisterHandler_GoogleAccountTaken(t *testing.T) {
	router, invites := newTestRouterWithInvites(t)
	rr := postJSON(router, "/api/auth/register", registerBody("alice", "alice2", newInviteCode(t, invites)))
	assert.Equal(t, http.StatusConflict, rr.Code)
}

func TestRegisterHandler_EmptyUsername(t *testing.T) {
	router, invites := newTestRouterWithInvites(t)
	rr := postJSON(router, "/api/auth/register", registerBody("bob", "", newInviteCode(t, invites)))
	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestRegisterHandler_InvalidToken(t *testing.T) {
	router, invites := newTestRouterWithInvites(t)
	rr := postJSON(router, "/api/auth/register", registerBody("invalid", "bob", newInviteCode(t, invites)))
	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestPasswordLoginRouteRemoved(t *testing.T) {
	rr := postJSON(newTestRouter(t), "/api/auth/login", `{"username":"alice","password":"x"}`)
	assert.Contains(t, []int{http.StatusNotFound, http.StatusMethodNotAllowed}, rr.Code)
}

func TestLogoutHandler_ClearsCookieAndReturns204(t *testing.T) {
	router := newTestRouter(t)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	require.Equal(t, http.StatusNoContent, rr.Code)

	cookie := sessionCookie(rr)
	require.NotNil(t, cookie, "expected session cookie to be set in response (clearing it)")
	assert.Equal(t, -1, cookie.MaxAge, "session cookie MaxAge should be -1 to delete it")
	assert.Equal(t, "", cookie.Value, "session cookie value should be empty")
}
