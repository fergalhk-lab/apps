// internal/handler/preferences_test.go
package handler_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// servePreferences calls /api/preferences with the given method, body and session cookie.
// A nil cookie makes an unauthenticated request.
func servePreferences(router http.Handler, method, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/preferences", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	return rr
}

// assertPreferences asserts that GET /api/me reports the given favourite group.
func assertPreferences(t *testing.T, router http.Handler, cookie *http.Cookie, favouriteGroupID string) {
	t.Helper()
	var me struct {
		Preferences struct {
			FavouriteGroupID string `json:"favouriteGroupID"`
		} `json:"preferences"`
	}
	getJSON(t, router, cookie, "/api/me", &me)
	assert.Equal(t, favouriteGroupID, me.Preferences.FavouriteGroupID)
}

// setFavourite sets the favourite group and requires that it succeeds.
func setFavourite(t *testing.T, router http.Handler, cookie *http.Cookie, groupID string) {
	t.Helper()
	rr := servePreferences(router, http.MethodPut, `{"favouriteGroupID":"`+groupID+`"}`, cookie)
	require.Equal(t, http.StatusOK, rr.Code, "set favourite: %s", rr.Body.String())
}

func newPreferencesTestRouter(t *testing.T) (http.Handler, string) {
	t.Helper()
	return newTestRouterWithFXRates(t, map[string]float64{"USD": 1, "EUR": 1})
}

func TestPreferences_RequiresAuth(t *testing.T) {
	router, _ := newPreferencesTestRouter(t)

	rr := servePreferences(router, http.MethodPut, `{}`, nil)
	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestPreferences_GetRouteRemoved(t *testing.T) {
	router, _ := newPreferencesTestRouter(t)
	alice, _ := loginAs(t, router, "alice")

	rr := servePreferences(router, http.MethodGet, "", alice)
	assert.Equal(t, http.StatusMethodNotAllowed, rr.Code)
}

func TestPreferences_GetDefault(t *testing.T) {
	router, _ := newPreferencesTestRouter(t)

	alice, _ := loginAs(t, router, "alice")
	assertPreferences(t, router, alice, "")
}

func TestPreferences_PutThenGet(t *testing.T) {
	router, groupID := newPreferencesTestRouter(t)
	alice, _ := loginAs(t, router, "alice")

	rr := servePreferences(router, http.MethodPut, `{"favouriteGroupID":"`+groupID+`"}`, alice)
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.JSONEq(t, `{"favouriteGroupID":"`+groupID+`"}`, rr.Body.String())

	assertPreferences(t, router, alice, groupID)
	bob, _ := loginAs(t, router, "bob")
	assertPreferences(t, router, bob, "")
}

func TestPreferences_PutEmptyObjectClears(t *testing.T) {
	router, groupID := newPreferencesTestRouter(t)
	alice, _ := loginAs(t, router, "alice")
	setFavourite(t, router, alice, groupID)

	rr := servePreferences(router, http.MethodPut, `{}`, alice)
	assert.Equal(t, http.StatusOK, rr.Code)

	assertPreferences(t, router, alice, "")
}

func TestPreferences_PutNotMember(t *testing.T) {
	router, _ := newPreferencesTestRouter(t)
	alice, _ := loginAs(t, router, "alice")

	rr := servePreferences(router, http.MethodPut, `{"favouriteGroupID":"no-such-group"}`, alice)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.JSONEq(t, `{"error":"not a member of group"}`, rr.Body.String())
}

func TestPreferences_PutInvalidBody(t *testing.T) {
	router, groupID := newPreferencesTestRouter(t)
	alice, _ := loginAs(t, router, "alice")
	setFavourite(t, router, alice, groupID)

	rr := servePreferences(router, http.MethodPut, `not json`, alice)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.JSONEq(t, `{"error":"invalid request body"}`, rr.Body.String())

	assertPreferences(t, router, alice, groupID)
}
