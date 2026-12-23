// internal/handler/groups_test.go
package handler_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const adminGroupsPath = "/api/admin/groups"

// createGroup creates a GBP group as the cookie's user and returns its ID.
func createGroup(t *testing.T, router http.Handler, cookie *http.Cookie, name string, memberIDs ...string) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"name": name, "currency": "GBP", "members": memberIDs})
	require.NoError(t, err)
	rr := serve(router, http.MethodPost, "/api/groups", string(body), cookie)
	require.Equal(t, http.StatusCreated, rr.Code, "create group: %s", rr.Body.String())
	var resp struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	require.NotEmpty(t, resp.ID)
	return resp.ID
}

// newTripRouter returns a router in which bob is the only member of the group
// Trip. It also returns the path of that group.
func newTripRouter(t *testing.T) (http.Handler, string) {
	t.Helper()
	router := newPermissionsTestRouter(t)
	bob, _ := loginAs(t, router, "bob")
	return router, "/api/groups/" + createGroup(t, router, bob, "Trip")
}

// assertTripStatus sends a request for Trip, or for a sub-path of it, as
// username and asserts the response status.
func assertTripStatus(t *testing.T, username, method, subPath string, want int) {
	t.Helper()
	router, path := newTripRouter(t)
	cookie, _ := loginAs(t, router, username)

	rr := serve(router, method, path+subPath, "", cookie)

	assert.Equal(t, want, rr.Code, rr.Body.String())
}

// groupCount returns the number of groups that username is a member of.
func groupCount(t *testing.T, router http.Handler, username string) int {
	t.Helper()
	cookie, _ := loginAs(t, router, username)
	var groups []map[string]any
	getJSON(t, router, cookie, "/api/groups", &groups)
	return len(groups)
}

func TestGetGroup_MemberGets200(t *testing.T) {
	assertTripStatus(t, "bob", http.MethodGet, "", http.StatusOK)
}

func TestGetGroup_NonMemberGets403(t *testing.T) {
	assertTripStatus(t, "carol", http.MethodGet, "", http.StatusForbidden)
}

func TestGetGroup_AdminNonMemberGets200(t *testing.T) {
	assertTripStatus(t, "admin", http.MethodGet, "", http.StatusOK)
}

func TestGetGroup_UserWhoLeftGets403(t *testing.T) {
	router := newPermissionsTestRouter(t)
	bob, _ := loginAs(t, router, "bob")
	carol, carolID := loginAs(t, router, "carol")
	path := "/api/groups/" + createGroup(t, router, bob, "Trip", carolID)

	rr := serve(router, http.MethodDelete, path+"/members/"+carolID, "", carol)
	require.Equal(t, http.StatusNoContent, rr.Code, "leave group: %s", rr.Body.String())

	rr = serve(router, http.MethodGet, path, "", carol)
	assert.Equal(t, http.StatusForbidden, rr.Code, rr.Body.String())
}

func TestGetGroup_UnknownGroup(t *testing.T) {
	router := newPermissionsTestRouter(t)
	tests := []struct {
		username string
		want     int
	}{
		{username: "carol", want: http.StatusForbidden},
		{username: "admin", want: http.StatusNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.username, func(t *testing.T) {
			cookie, _ := loginAs(t, router, tc.username)

			rr := serve(router, http.MethodGet, "/api/groups/no-such-group", "", cookie)

			assert.Equal(t, tc.want, rr.Code, rr.Body.String())
		})
	}
}

func TestListEvents_MemberGets200(t *testing.T) {
	assertTripStatus(t, "bob", http.MethodGet, "/expenses", http.StatusOK)
}

func TestListEvents_NonMemberGets403(t *testing.T) {
	assertTripStatus(t, "carol", http.MethodGet, "/expenses", http.StatusForbidden)
}

func TestListEvents_AdminNonMemberGets200(t *testing.T) {
	assertTripStatus(t, "admin", http.MethodGet, "/expenses", http.StatusOK)
}

func TestDeleteGroup_NonMemberGets403(t *testing.T) {
	router, path := newTripRouter(t)
	carol, _ := loginAs(t, router, "carol")

	rr := serve(router, http.MethodDelete, path, "", carol)

	assert.Equal(t, http.StatusForbidden, rr.Code, rr.Body.String())
	assert.Equal(t, 1, groupCount(t, router, "bob"))
}

func TestDeleteGroup_MemberGets204(t *testing.T) {
	assertTripStatus(t, "bob", http.MethodDelete, "", http.StatusNoContent)
}

func TestDeleteGroup_AdminNonMemberGets204(t *testing.T) {
	router, path := newTripRouter(t)
	admin, _ := loginAs(t, router, "admin")

	rr := serve(router, http.MethodDelete, path, "", admin)

	assert.Equal(t, http.StatusNoContent, rr.Code, rr.Body.String())
	assert.Zero(t, groupCount(t, router, "bob"))
}

func TestAdminGroups_AdminGetsAllGroups(t *testing.T) {
	router := newPermissionsTestRouter(t)
	bob, bobID := loginAs(t, router, "bob")
	carol, carolID := loginAs(t, router, "carol")
	admin, _ := loginAs(t, router, "admin")
	tripID := createGroup(t, router, bob, "Trip")
	flatID := createGroup(t, router, carol, "Flat")

	var groups []map[string]any
	getJSON(t, router, admin, adminGroupsPath, &groups)

	member := func(id, username string) []any {
		return []any{map[string]any{"id": id, "username": username}}
	}
	assert.Equal(t, []map[string]any{
		{"id": flatID, "name": "Flat", "currency": "GBP", "members": member(carolID, "carol")},
		{"id": tripID, "name": "Trip", "currency": "GBP", "members": member(bobID, "bob")},
	}, groups)
}

func TestAdminGroups_NoGroupsGivesEmptyArray(t *testing.T) {
	router := newPermissionsTestRouter(t)
	admin, _ := loginAs(t, router, "admin")

	rr := serve(router, http.MethodGet, adminGroupsPath, "", admin)

	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	require.JSONEq(t, `[]`, rr.Body.String())
}

func TestAdminGroups_NonAdminGets403(t *testing.T) {
	router, _ := newTripRouter(t)
	bob, _ := loginAs(t, router, "bob")

	rr := serve(router, http.MethodGet, adminGroupsPath, "", bob)

	assert.Equal(t, http.StatusForbidden, rr.Code)
	assert.JSONEq(t, `{"error":"permission denied"}`, rr.Body.String())
}

func TestAdminGroups_NoSessionGets401(t *testing.T) {
	router := newPermissionsTestRouter(t)

	rr := serve(router, http.MethodGet, adminGroupsPath, "", nil)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}
