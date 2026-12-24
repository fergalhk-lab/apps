// internal/handler/users_test.go
package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newPermissionsTestRouter returns a router with the users admin, bob and carol.
func newPermissionsTestRouter(t *testing.T) http.Handler {
	t.Helper()
	router, invites := newTestRouterWithInvites(t)
	adminCode, err := invites.GenerateInvite(context.Background(), true)
	require.NoError(t, err)

	for name, code := range map[string]string{
		"admin": adminCode,
		"bob":   newInviteCode(t, invites),
		"carol": newInviteCode(t, invites),
	} {
		rr := postJSON(router, "/api/auth/register", registerBody(name, name, code))
		require.Equal(t, http.StatusOK, rr.Code, "register %s: %s", name, rr.Body.String())
	}
	return router
}

// serve sends a request with the given session cookie.
// A nil cookie makes an unauthenticated request.
func serve(router http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	return rr
}

// setInvitePermission sets a user's invite permission and requires that it succeeds.
func setInvitePermission(t *testing.T, router http.Handler, admin *http.Cookie, userID string, invite bool) {
	t.Helper()
	setUserPermissions(t, router, admin, userID, domain.Permissions{Invite: invite})
}

// setUserPermissions sets a user's permissions and requires that it succeeds.
func setUserPermissions(t *testing.T, router http.Handler, admin *http.Cookie, userID string, p domain.Permissions) {
	t.Helper()
	body, err := json.Marshal(p)
	require.NoError(t, err)
	rr := serve(router, http.MethodPatch, "/api/users/"+userID+"/permissions", string(body), admin)
	require.Equal(t, http.StatusOK, rr.Code, "set permissions: %s", rr.Body.String())
	require.JSONEq(t, string(body), rr.Body.String())
}

func inviteCodeFrom(t *testing.T, rr *httptest.ResponseRecorder) string {
	t.Helper()
	require.Equal(t, http.StatusCreated, rr.Code, "invite: %s", rr.Body.String())
	var resp map[string]string
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	require.NotEmpty(t, resp["code"])
	return resp["code"]
}

func TestInvites_AdminCanInvite(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")

	inviteCodeFrom(t, serve(router, http.MethodPost, "/api/invites", "", admin))
}

func TestInvites_UserWithoutPermissionGets403(t *testing.T) {
	router := newPermissionsTestRouter(t)
	bob, _ := loginAs(t, router, "bob")

	rr := serve(router, http.MethodPost, "/api/invites", "", bob)
	assert.Equal(t, http.StatusForbidden, rr.Code)
}

func TestInvites_GrantedUserCanInvite(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	bob, bobID := loginAs(t, router, "bob")

	setInvitePermission(t, router, admin, bobID, true)

	inviteCodeFrom(t, serve(router, http.MethodPost, "/api/invites", "", bob))
}

func TestInvites_RevokeAppliesToExistingSession(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	bob, bobID := loginAs(t, router, "bob")
	setInvitePermission(t, router, admin, bobID, true)
	inviteCodeFrom(t, serve(router, http.MethodPost, "/api/invites", "", bob))

	setInvitePermission(t, router, admin, bobID, false)

	rr := serve(router, http.MethodPost, "/api/invites", "", bob)
	assert.Equal(t, http.StatusForbidden, rr.Code)
}

func TestInvites_BodyCannotMakeAdminInvite(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	bob, bobID := loginAs(t, router, "bob")
	setInvitePermission(t, router, admin, bobID, true)

	code := inviteCodeFrom(t, serve(router, http.MethodPost, "/api/invites", `{"isAdmin":true}`, bob))

	rr := postJSON(router, "/api/auth/register", registerBody("dave", "dave", code))
	require.Equal(t, http.StatusOK, rr.Code, "register dave: %s", rr.Body.String())
	dave := sessionCookie(rr)
	require.NotNil(t, dave)

	rr = serve(router, http.MethodGet, "/api/me", "", dave)
	require.Equal(t, http.StatusOK, rr.Code)
	var me struct {
		Username string `json:"username"`
		IsAdmin  *bool  `json:"isAdmin"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&me))
	assert.Equal(t, "dave", me.Username)
	require.NotNil(t, me.IsAdmin, "me response must include isAdmin")
	assert.False(t, *me.IsAdmin)
}

func TestInvites_RequiresAuth(t *testing.T) {
	router := newPermissionsTestRouter(t)

	rr := serve(router, http.MethodPost, "/api/invites", "", nil)
	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestInvites_OldAdminRouteRemoved(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")

	rr := serve(router, http.MethodPost, "/api/admin/invites", `{}`, admin)
	assert.Equal(t, http.StatusNotFound, rr.Code)
}

func TestSetPermissions_NonAdminGets403(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	bob, bobID := loginAs(t, router, "bob")
	_, carolID := loginAs(t, router, "carol")
	path := "/api/users/" + carolID + "/permissions"

	rr := serve(router, http.MethodPatch, path, `{"invite":true}`, bob)
	assert.Equal(t, http.StatusForbidden, rr.Code)

	// The invite permission does not let a user grant permissions.
	setInvitePermission(t, router, admin, bobID, true)
	rr = serve(router, http.MethodPatch, path, `{"invite":true}`, bob)
	assert.Equal(t, http.StatusForbidden, rr.Code)
}

func TestSetPermissions_UnknownUserGets404(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")

	rr := serve(router, http.MethodPatch, "/api/users/no-such-id/permissions", `{"invite":true}`, admin)
	assert.Equal(t, http.StatusNotFound, rr.Code)
	assert.JSONEq(t, `{"error":"user not found"}`, rr.Body.String())
}

func TestSetPermissions_InvalidBodyGets400(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	_, bobID := loginAs(t, router, "bob")

	rr := serve(router, http.MethodPatch, "/api/users/"+bobID+"/permissions", `not json`, admin)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.JSONEq(t, `{"error":"invalid request body"}`, rr.Body.String())
}

func TestSetPermissions_EmptyObjectGets400(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	bob, bobID := loginAs(t, router, "bob")
	setInvitePermission(t, router, admin, bobID, true)

	rr := serve(router, http.MethodPatch, "/api/users/"+bobID+"/permissions", `{}`, admin)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.JSONEq(t, `{"error":"at least one permission is required"}`, rr.Body.String())

	// The request changed nothing.
	inviteCodeFrom(t, serve(router, http.MethodPost, "/api/invites", "", bob))
}

func TestSetPermissions_PatchKeepsOtherFlag(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	_, bobID := loginAs(t, router, "bob")
	setUserPermissions(t, router, admin, bobID, domain.Permissions{ManageFX: true})
	path := "/api/users/" + bobID + "/permissions"

	rr := serve(router, http.MethodPatch, path, `{"invite":true}`, admin)
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.JSONEq(t, `{"invite":true,"manageFX":true}`, rr.Body.String())

	permissions := listUserPermissions(t, router, admin)
	assert.Equal(t, map[string]any{"invite": true, "manageFX": true}, permissions["bob"])

	rr = serve(router, http.MethodPatch, path, `{"invite":false}`, admin)
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.JSONEq(t, `{"invite":false,"manageFX":true}`, rr.Body.String())
}

func TestMe_ReturnsProfile(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, adminID := loginAs(t, router, "admin")
	bob, bobID := loginAs(t, router, "bob")
	setInvitePermission(t, router, admin, bobID, true)

	rr := serve(router, http.MethodGet, "/api/me", "", bob)
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.JSONEq(t, `{"id":"`+bobID+`","username":"bob","isAdmin":false,"permissions":{"invite":true,"manageFX":false},"capabilities":{"invite":true,"manageUsers":false,"setAdmin":false,"manageFX":false,"manageGroups":false},"preferences":{"favouriteGroupID":""}}`, rr.Body.String())

	rr = serve(router, http.MethodGet, "/api/me", "", admin)
	assert.Equal(t, http.StatusOK, rr.Code)
	assert.JSONEq(t, `{"id":"`+adminID+`","username":"admin","isAdmin":true,"permissions":{"invite":false,"manageFX":false},"capabilities":{"invite":true,"manageUsers":true,"setAdmin":true,"manageFX":true,"manageGroups":true},"preferences":{"favouriteGroupID":""}}`, rr.Body.String())
}

func TestMe_RequiresAuth(t *testing.T) {
	router := newPermissionsTestRouter(t)

	rr := serve(router, http.MethodGet, "/api/me", "", nil)
	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

// listUserPermissions returns each user's permissions from GET /api/users, keyed by username.
func listUserPermissions(t *testing.T, router http.Handler, cookie *http.Cookie) map[any]any {
	t.Helper()
	rr := serve(router, http.MethodGet, "/api/users", "", cookie)
	require.Equal(t, http.StatusOK, rr.Code, "list users: %s", rr.Body.String())
	var resp struct {
		Users []map[string]any `json:"users"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	permissions := make(map[any]any, len(resp.Users))
	for _, u := range resp.Users {
		permissions[u["username"]] = u["permissions"]
	}
	return permissions
}

func TestListUsers_IncludesPermissions(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	bob, bobID := loginAs(t, router, "bob")
	setInvitePermission(t, router, admin, bobID, true)

	permissions := listUserPermissions(t, router, bob)
	assert.Equal(t, map[string]any{"invite": true, "manageFX": false}, permissions["bob"])
}

func adminPath(id string) string {
	return "/api/users/" + id + "/admin"
}

// setAdmin sets a user's admin role and requires that it succeeds.
func setAdmin(t *testing.T, router http.Handler, admin *http.Cookie, userID string, isAdmin bool) {
	t.Helper()
	body, err := json.Marshal(map[string]bool{"isAdmin": isAdmin})
	require.NoError(t, err)
	rr := serve(router, http.MethodPut, adminPath(userID), string(body), admin)
	require.Equal(t, http.StatusOK, rr.Code, "set admin: %s", rr.Body.String())
	require.JSONEq(t, string(body), rr.Body.String())
}

func TestSetAdmin_GrantAndRemove(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	bob, bobID := loginAs(t, router, "bob")
	_, carolID := loginAs(t, router, "carol")

	setAdmin(t, router, admin, bobID, true)
	setInvitePermission(t, router, bob, carolID, true)
	setAdmin(t, router, admin, bobID, false)
}

func TestSetAdmin_NonAdminGets403(t *testing.T) {
	router := newPermissionsTestRouter(t)
	bob, _ := loginAs(t, router, "bob")
	_, carolID := loginAs(t, router, "carol")

	rr := serve(router, http.MethodPut, adminPath(carolID), `{"isAdmin":true}`, bob)
	assert.Equal(t, http.StatusForbidden, rr.Code)
}

func TestSetAdmin_SelfChangeGets409(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, adminID := loginAs(t, router, "admin")

	rr := serve(router, http.MethodPut, adminPath(adminID), `{"isAdmin":false}`, admin)
	assert.Equal(t, http.StatusConflict, rr.Code)
	assert.JSONEq(t, `{"error":"cannot change your own admin role"}`, rr.Body.String())

	rr = serve(router, http.MethodGet, "/api/me", "", admin)
	require.Equal(t, http.StatusOK, rr.Code)
	var me struct {
		IsAdmin bool `json:"isAdmin"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&me))
	assert.True(t, me.IsAdmin)
}

func TestSetAdmin_UnknownUserGets404(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")

	rr := serve(router, http.MethodPut, adminPath("no-such-id"), `{"isAdmin":true}`, admin)
	assert.Equal(t, http.StatusNotFound, rr.Code)
	assert.JSONEq(t, `{"error":"user not found"}`, rr.Body.String())
}

func TestSetAdmin_InvalidBodyGets400(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	_, bobID := loginAs(t, router, "bob")

	rr := serve(router, http.MethodPut, adminPath(bobID), `not json`, admin)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.JSONEq(t, `{"error":"invalid request body"}`, rr.Body.String())
}

func TestSetAdmin_MissingFieldGets400(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	_, bobID := loginAs(t, router, "bob")
	setAdmin(t, router, admin, bobID, true)

	rr := serve(router, http.MethodPut, adminPath(bobID), `{}`, admin)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.JSONEq(t, `{"error":"isAdmin is required"}`, rr.Body.String())

	rr = serve(router, http.MethodGet, "/api/users", "", admin)
	require.Equal(t, http.StatusOK, rr.Code)
	var resp struct {
		Users []map[string]any `json:"users"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	isAdmin := make(map[any]any, len(resp.Users))
	for _, u := range resp.Users {
		isAdmin[u["username"]] = u["isAdmin"]
	}
	assert.Equal(t, true, isAdmin["bob"])
}

func TestSetAdmin_RemovalAppliesToExistingSession(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")
	_, bobID := loginAs(t, router, "bob")
	_, carolID := loginAs(t, router, "carol")
	setAdmin(t, router, admin, bobID, true)
	bob, _ := loginAs(t, router, "bob")

	setAdmin(t, router, admin, bobID, false)

	rr := serve(router, http.MethodPatch, "/api/users/"+carolID+"/permissions", `{"invite":true}`, bob)
	assert.Equal(t, http.StatusForbidden, rr.Code)
	rr = serve(router, http.MethodPut, adminPath(carolID), `{"isAdmin":true}`, bob)
	assert.Equal(t, http.StatusForbidden, rr.Code)
}

func TestSetAdmin_RequiresAuth(t *testing.T) {
	router := newPermissionsTestRouter(t)
	_, bobID := loginAs(t, router, "bob")

	rr := serve(router, http.MethodPut, adminPath(bobID), `{"isAdmin":true}`, nil)
	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}
