// internal/handler/expenses_test.go
package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/fergalhk-lab/apps/billsplit/internal/fxrates"
	"github.com/fergalhk-lab/apps/billsplit/internal/handler"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

// newTestRouterWithFXRates creates a router with an fxrates cache seeded with
// the given rates (USD-based, so USD=1.0).
func newTestRouterWithFXRates(t *testing.T, rates map[string]float64) (http.Handler, string) {
	t.Helper()
	st := testutil.NewTestStore(t)
	ctx := context.Background()

	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "test-secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	groups := service.NewGroupService(st, zaptest.NewLogger(t))

	// Register alice and bob, create a EUR group
	codeA, err := invites.GenerateInvite(ctx, false)
	require.NoError(t, err)
	alice, err := auth.RegisterWithGoogle(ctx, "alice", "alice", codeA)
	require.NoError(t, err)

	codeB, err := invites.GenerateInvite(ctx, false)
	require.NoError(t, err)
	bob, err := auth.RegisterWithGoogle(ctx, "bob", "bob", codeB)
	require.NoError(t, err)

	groupID, err := groups.CreateGroup(ctx, alice.Claims.UserID, "Trip", "EUR", []string{bob.Claims.UserID})
	require.NoError(t, err)

	// Seed exchange rates into store
	ratesData := fxrates.Rates{Base: "USD", Rates: rates}
	raw, err := json.Marshal(ratesData)
	require.NoError(t, err)
	require.NoError(t, st.ForceWriteObject(ctx, fxrates.S3Key, raw))

	fxCache := fxrates.NewCache(st, zaptest.NewLogger(t))
	svc := handler.Services{
		Auth:        auth,
		Groups:      groups,
		Expenses:    service.NewExpenseService(st, time.Hour, zaptest.NewLogger(t)),
		Settlements: service.NewSettlementService(st, zaptest.NewLogger(t)),
		Invites:     invites,
		AuthZ:       service.NewAuthZService(st, zaptest.NewLogger(t)),
		Users:       service.NewUserService(st, zaptest.NewLogger(t)),
		Preferences: service.NewPreferencesService(st, zaptest.NewLogger(t)),
		FXRates:     fxCache,
	}
	return handler.NewRouter(svc, zaptest.NewLogger(t), false, "test-client-id"), groupID
}

// loginAs signs in username and returns the session cookie and the user's ID.
func loginAs(t *testing.T, router http.Handler, username string) (*http.Cookie, string) {
	t.Helper()
	rr := postJSON(router, "/api/auth/google", `{"credential":"`+username+`"}`)
	require.Equal(t, http.StatusOK, rr.Code)
	cookie := sessionCookie(rr)
	require.NotNil(t, cookie)

	var resp struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	require.NotEmpty(t, resp.ID)
	return cookie, resp.ID
}

// addExpense creates an expense via the API and returns its event ID.
func addExpense(t *testing.T, router http.Handler, cookie *http.Cookie, groupID, description, aliceID, bobID string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]interface{}{
		"description": description,
		"amount":      money.New(10000, "EUR"),
		"paidBy":      aliceID,
		"splits":      map[string]money.Money{aliceID: money.New(5000, "EUR"), bobID: money.New(5000, "EUR")},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/groups/"+groupID+"/expenses", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	require.Equal(t, http.StatusCreated, rr.Code, "add expense: %s", rr.Body.String())

	var resp map[string]string
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	return resp["id"]
}

// listEvents calls the list endpoint with the given raw query string and returns
// the decoded event count and reported total.
func listEvents(t *testing.T, router http.Handler, cookie *http.Cookie, groupID, query string) (int, int) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/groups/"+groupID+"/expenses"+query, nil)
	req.AddCookie(cookie)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code, "list events: %s", rr.Body.String())

	var resp struct {
		Events []map[string]interface{} `json:"events"`
		Total  int                      `json:"total"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	return len(resp.Events), resp.Total
}

// TestListEvents_ReversedQueryParam verifies the reversed flag is plumbed from
// the query string through to the service, and that anything unparseable falls
// back to the safe default of hiding cancelled expenses.
func TestListEvents_ReversedQueryParam(t *testing.T) {
	router, groupID := newTestRouterWithFXRates(t, map[string]float64{"USD": 1.0, "EUR": 0.9})
	cookie, aliceID := loginAs(t, router, "alice")
	_, bobID := loginAs(t, router, "bob")

	addExpense(t, router, cookie, groupID, "Kept", aliceID, bobID)
	cancelled := addExpense(t, router, cookie, groupID, "Cancelled", aliceID, bobID)

	req := httptest.NewRequest(http.MethodDelete, "/api/groups/"+groupID+"/expenses/"+cancelled, nil)
	req.AddCookie(cookie)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	require.Equal(t, http.StatusNoContent, rr.Code, "cancel expense: %s", rr.Body.String())

	tests := []struct {
		name  string
		query string
		want  int
	}{
		{name: "defaults to hiding reversed", query: "", want: 1},
		{name: "explicit false hides reversed", query: "?reversed=false", want: 1},
		{name: "true returns the full log", query: "?reversed=true", want: 3},
		{name: "unparseable falls back to false", query: "?reversed=banana", want: 1},
		{name: "empty value falls back to false", query: "?reversed=", want: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			count, total := listEvents(t, router, cookie, groupID, tc.query)
			assert.Equal(t, tc.want, count, "unexpected event count for query %q", tc.query)
			assert.Equal(t, tc.want, total, "total should match the events returned for query %q", tc.query)
		})
	}
}

func TestCancelExpense_NotCreatorReturns403(t *testing.T) {
	router, groupID := newTestRouterWithFXRates(t, map[string]float64{"USD": 1.0, "EUR": 0.9})
	aliceCookie, aliceID := loginAs(t, router, "alice")
	bobCookie, bobID := loginAs(t, router, "bob")

	eventID := addExpense(t, router, aliceCookie, groupID, "Dinner", aliceID, bobID)

	req := httptest.NewRequest(http.MethodDelete, "/api/groups/"+groupID+"/expenses/"+eventID, nil)
	req.AddCookie(bobCookie)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	require.Equal(t, http.StatusForbidden, rr.Code, "body: %s", rr.Body.String())
	assert.Contains(t, rr.Body.String(), "only the user who added this expense can cancel it")

	count, _ := listEvents(t, router, aliceCookie, groupID, "")
	assert.Equal(t, 1, count, "the expense must still be active")
}

// tripUsers holds the user IDs of the two members of the test group.
type tripUsers struct{ alice, bob string }

// post sends body to the group's sub-resource as the cookie's user. The JSON
// strings "alice" and "bob" in body are replaced with the IDs of those users.
func post(router http.Handler, cookie *http.Cookie, users tripUsers, groupID, resource, body string) *httptest.ResponseRecorder {
	body = strings.NewReplacer(`"alice"`, `"`+users.alice+`"`, `"bob"`, `"`+users.bob+`"`).Replace(body)
	req := httptest.NewRequest(http.MethodPost, "/api/groups/"+groupID+"/"+resource, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	return rr
}

// getJSON decodes a successful GET response into v.
func getJSON(t *testing.T, router http.Handler, cookie *http.Cookie, path string, v any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(cookie)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code, "get %s: %s", path, rr.Body.String())
	require.NoError(t, json.NewDecoder(rr.Body).Decode(v))
}

// eurTripRouter returns a router for a EUR group, logged in as alice.
func eurTripRouter(t *testing.T) (http.Handler, *http.Cookie, string, tripUsers) {
	t.Helper()
	router, groupID := newTestRouterWithFXRates(t, map[string]float64{"USD": 1.0, "EUR": 0.9})
	cookie, aliceID := loginAs(t, router, "alice")
	_, bobID := loginAs(t, router, "bob")
	return router, cookie, groupID, tripUsers{alice: aliceID, bob: bobID}
}

// onlyEvent returns the single event recorded for the group.
func onlyEvent(t *testing.T, router http.Handler, cookie *http.Cookie, groupID string) domain.Event {
	t.Helper()
	var resp struct {
		Events []domain.Event `json:"events"`
	}
	getJSON(t, router, cookie, "/api/groups/"+groupID+"/expenses", &resp)
	require.Len(t, resp.Events, 1)
	return resp.Events[0]
}

const eurDinner = `{"description":"Dinner","amount":{"amount":1000,"currency":"EUR"},"paidBy":"alice",
	"splits":{"alice":{"amount":500,"currency":"EUR"},"bob":{"amount":500,"currency":"EUR"}}}`

// TestAddExpense_CrossCurrency verifies that an expense in another currency is
// converted to the group currency, with splits that still sum to the total.
func TestAddExpense_CrossCurrency(t *testing.T) {
	router, cookie, groupID, users := eurTripRouter(t)

	rr := post(router, cookie, users, groupID, "expenses", `{"description":"Dinner","amount":{"amount":10001,"currency":"USD"},"paidBy":"alice",
		"splits":{"alice":{"amount":5001,"currency":"USD"},"bob":{"amount":5000,"currency":"USD"}}}`)
	require.Equal(t, http.StatusCreated, rr.Code, rr.Body.String())

	event := onlyEvent(t, router, cookie, groupID)
	assert.Equal(t, money.New(9001, "EUR"), event.Amount)
	assert.Equal(t, map[string]money.Money{users.alice: money.New(4501, "EUR"), users.bob: money.New(4500, "EUR")}, event.Splits)
	assert.Equal(t, &money.Money{Amount: 10001, Currency: "USD"}, event.OriginalExpense)
}

func TestAddExpense_SameCurrencyHasNoOriginalExpense(t *testing.T) {
	router, cookie, groupID, users := eurTripRouter(t)

	rr := post(router, cookie, users, groupID, "expenses", eurDinner)
	require.Equal(t, http.StatusCreated, rr.Code, rr.Body.String())

	assert.Nil(t, onlyEvent(t, router, cookie, groupID).OriginalExpense)
}

func TestAddExpense_RejectsFractionalMinorAmount(t *testing.T) {
	router, cookie, groupID, users := eurTripRouter(t)

	rr := post(router, cookie, users, groupID, "expenses", `{"description":"Dinner","amount":{"amount":12.5,"currency":"EUR"},"paidBy":"alice",
		"splits":{"alice":{"amount":12,"currency":"EUR"}}}`)
	assert.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
}

func TestAddExpense_RejectsMalformedCurrency(t *testing.T) {
	router, cookie, groupID, users := eurTripRouter(t)

	for _, currency := range []string{"eur", ""} {
		rr := post(router, cookie, users, groupID, "expenses", `{"description":"Dinner","amount":{"amount":100,"currency":"`+currency+`"},"paidBy":"alice",
			"splits":{"alice":{"amount":100,"currency":"`+currency+`"}}}`)
		assert.Equal(t, http.StatusBadRequest, rr.Code, "currency %q", currency)
		assert.Contains(t, rr.Body.String(), "invalid currency code", "currency %q", currency)
	}
}

func TestAddExpense_RejectsSplitsThatDoNotSum(t *testing.T) {
	router, cookie, groupID, users := eurTripRouter(t)

	rr := post(router, cookie, users, groupID, "expenses", `{"description":"Dinner","amount":{"amount":10001,"currency":"USD"},"paidBy":"alice",
		"splits":{"alice":{"amount":5000,"currency":"USD"},"bob":{"amount":5000,"currency":"USD"}}}`)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	// The error names the input currency: the check runs before conversion.
	assert.Contains(t, rr.Body.String(), "splits sum USD 100.00 does not equal total USD 100.01")
}

func TestAddSettlement_RejectsFractionalMinorAmount(t *testing.T) {
	router, cookie, groupID, users := eurTripRouter(t)

	rr := post(router, cookie, users, groupID, "settlements", `{"from":"bob","to":"alice","amount":{"amount":12.5,"currency":"EUR"}}`)
	assert.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
}

func TestAddSettlement_RejectsMalformedCurrency(t *testing.T) {
	router, cookie, groupID, users := eurTripRouter(t)

	rr := post(router, cookie, users, groupID, "settlements", `{"from":"bob","to":"alice","amount":{"amount":100,"currency":"eur"}}`)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "invalid currency code")
}

func TestGetGroup_ReturnsMoneyBalances(t *testing.T) {
	router, cookie, groupID, users := eurTripRouter(t)

	rr := post(router, cookie, users, groupID, "expenses", eurDinner)
	require.Equal(t, http.StatusCreated, rr.Code, rr.Body.String())

	var detail service.GroupDetail
	getJSON(t, router, cookie, "/api/groups/"+groupID, &detail)
	assert.Equal(t, map[string]money.Money{users.alice: money.New(500, "EUR"), users.bob: money.New(-500, "EUR")}, detail.Balances)
	assert.Equal(t, []domain.Settlement{{From: users.bob, To: users.alice, Amount: money.New(500, "EUR")}}, detail.Settlements)
}

func TestCreateGroup_RejectsMalformedCurrency(t *testing.T) {
	router, cookie, _, _ := eurTripRouter(t)

	req := httptest.NewRequest(http.MethodPost, "/api/groups", strings.NewReader(`{"name":"Trip","currency":"eur","members":[]}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
	assert.Contains(t, rr.Body.String(), "invalid currency code")
}

func TestCreateGroupHandler_UsernameMemberIsBadRequest(t *testing.T) {
	router, cookie, _, _ := eurTripRouter(t)

	req := httptest.NewRequest(http.MethodPost, "/api/groups", strings.NewReader(`{"name":"Trip","currency":"EUR","members":["bob"]}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code, "create group: %s", rr.Body.String())
}

func TestAddExpense_DuplicateReturns429(t *testing.T) {
	router, cookie, groupID, users := eurTripRouter(t)

	rr := post(router, cookie, users, groupID, "expenses", eurDinner)
	require.Equal(t, http.StatusCreated, rr.Code, rr.Body.String())

	rr = post(router, cookie, users, groupID, "expenses", eurDinner)
	require.Equal(t, http.StatusTooManyRequests, rr.Code, rr.Body.String())
	var resp struct {
		Error string `json:"error"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	assert.Equal(t, service.ErrDuplicateExpense.Error(), resp.Error)

	_, total := listEvents(t, router, cookie, groupID, "")
	assert.Equal(t, 1, total)
}

// TestAddExpense_CrossCurrencyDuplicateReturns429 verifies that duplicates are
// detected for expenses that are converted to the group currency.
func TestAddExpense_CrossCurrencyDuplicateReturns429(t *testing.T) {
	router, cookie, groupID, users := eurTripRouter(t)

	const usdDinner = `{"description":"Dinner","amount":{"amount":1000,"currency":"USD"},"paidBy":"alice",
		"splits":{"alice":{"amount":500,"currency":"USD"},"bob":{"amount":500,"currency":"USD"}}}`

	rr := post(router, cookie, users, groupID, "expenses", usdDinner)
	require.Equal(t, http.StatusCreated, rr.Code, rr.Body.String())

	rr = post(router, cookie, users, groupID, "expenses", usdDinner)
	assert.Equal(t, http.StatusTooManyRequests, rr.Code, rr.Body.String())
}

func TestAddExpense_NonDuplicateServiceErrorStays400(t *testing.T) {
	router, cookie, groupID, users := eurTripRouter(t)

	rr := post(router, cookie, users, groupID, "expenses", `{"description":"Dinner","amount":{"amount":1000,"currency":"EUR"},"paidBy":"not-a-member",
		"splits":{"alice":{"amount":500,"currency":"EUR"},"bob":{"amount":500,"currency":"EUR"}}}`)
	assert.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
}
