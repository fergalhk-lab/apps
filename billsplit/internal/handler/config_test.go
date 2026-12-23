// internal/handler/config_test.go
package handler_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// serveConfig calls /api/config with the given method, body and session cookie.
// A nil cookie makes an unauthenticated request.
func serveConfig(router http.Handler, method, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	return rr
}

// assertConfig asserts that GET /api/config reports the given favourite group.
func assertConfig(t *testing.T, router http.Handler, cookie *http.Cookie, favouriteGroupID string) {
	t.Helper()
	rr := serveConfig(router, http.MethodGet, "", cookie)
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.JSONEq(t, `{"favouriteGroupID":"`+favouriteGroupID+`"}`, rr.Body.String())
}

// setFavourite sets the favourite group and requires that it succeeds.
func setFavourite(t *testing.T, router http.Handler, cookie *http.Cookie, groupID string) {
	t.Helper()
	rr := serveConfig(router, http.MethodPut, `{"favouriteGroupID":"`+groupID+`"}`, cookie)
	require.Equal(t, http.StatusOK, rr.Code, "set favourite: %s", rr.Body.String())
}

func newConfigTestRouter(t *testing.T) (http.Handler, string) {
	t.Helper()
	return newTestRouterWithFXRates(t, map[string]float64{"USD": 1, "EUR": 1})
}

func TestConfig_RequiresAuth(t *testing.T) {
	router, _ := newConfigTestRouter(t)

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			rr := serveConfig(router, method, `{}`, nil)
			assert.Equal(t, http.StatusUnauthorized, rr.Code)
		})
	}
}

func TestConfig_GetDefault(t *testing.T) {
	router, _ := newConfigTestRouter(t)

	alice, _ := loginAs(t, router, "alice")
	assertConfig(t, router, alice, "")
}

func TestConfig_PutThenGet(t *testing.T) {
	router, groupID := newConfigTestRouter(t)
	alice, _ := loginAs(t, router, "alice")

	rr := serveConfig(router, http.MethodPut, `{"favouriteGroupID":"`+groupID+`"}`, alice)
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.JSONEq(t, `{"favouriteGroupID":"`+groupID+`"}`, rr.Body.String())

	assertConfig(t, router, alice, groupID)
	bob, _ := loginAs(t, router, "bob")
	assertConfig(t, router, bob, "")
}

func TestConfig_PutEmptyObjectClears(t *testing.T) {
	router, groupID := newConfigTestRouter(t)
	alice, _ := loginAs(t, router, "alice")
	setFavourite(t, router, alice, groupID)

	rr := serveConfig(router, http.MethodPut, `{}`, alice)
	assert.Equal(t, http.StatusOK, rr.Code)

	assertConfig(t, router, alice, "")
}

func TestConfig_PutNotMember(t *testing.T) {
	router, _ := newConfigTestRouter(t)
	alice, _ := loginAs(t, router, "alice")

	rr := serveConfig(router, http.MethodPut, `{"favouriteGroupID":"no-such-group"}`, alice)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.JSONEq(t, `{"error":"not a member of group"}`, rr.Body.String())
}

func TestConfig_PutInvalidBody(t *testing.T) {
	router, groupID := newConfigTestRouter(t)
	alice, _ := loginAs(t, router, "alice")
	setFavourite(t, router, alice, groupID)

	rr := serveConfig(router, http.MethodPut, `not json`, alice)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.JSONEq(t, `{"error":"invalid request body"}`, rr.Body.String())

	assertConfig(t, router, alice, groupID)
}
