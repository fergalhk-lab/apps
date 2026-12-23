// internal/handler/fxadmin_test.go
package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/fxrates"
	"github.com/fergalhk-lab/apps/billsplit/internal/handler"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

const fxAdminPath = "/api/admin/fxrates"

var (
	fxProviderUpdated = time.Date(2026, 12, 23, 0, 2, 0, 0, time.UTC)
	fxSynced          = time.Date(2026, 12, 23, 6, 0, 0, 0, time.UTC)
)

// newFXAdminTestRouter returns a router with the users admin and bob, and the
// store behind it. The store has no rates file.
func newFXAdminTestRouter(t *testing.T) (http.Handler, store.Store) {
	t.Helper()
	st := testutil.NewTestStore(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "test-secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	svc := handler.Services{
		Auth:        auth,
		Groups:      service.NewGroupService(st, zaptest.NewLogger(t)),
		Expenses:    service.NewExpenseService(st, time.Hour, zaptest.NewLogger(t)),
		Settlements: service.NewSettlementService(st, zaptest.NewLogger(t)),
		Invites:     invites,
		AuthZ:       service.NewAuthZService(st, zaptest.NewLogger(t)),
		Users:       service.NewUserService(st, zaptest.NewLogger(t)),
		Preferences: service.NewPreferencesService(st, zaptest.NewLogger(t)),
		FXRates:     fxrates.NewCache(st, zaptest.NewLogger(t)),
	}
	router := handler.NewRouter(svc, zaptest.NewLogger(t), false, "test-client-id")

	adminCode, err := invites.GenerateInvite(context.Background(), true)
	require.NoError(t, err)
	for name, code := range map[string]string{
		"admin": adminCode,
		"bob":   newInviteCode(t, invites),
	} {
		rr := postJSON(router, "/api/auth/register", registerBody(name, name, code))
		require.Equal(t, http.StatusOK, rr.Code, "register %s: %s", name, rr.Body.String())
	}
	return router, st
}

func writeRates(t *testing.T, st store.Store, rates fxrates.Rates) {
	t.Helper()
	raw, err := json.Marshal(rates)
	require.NoError(t, err)
	writeRawRates(t, st, raw)
}

func writeRawRates(t *testing.T, st store.Store, raw []byte) {
	t.Helper()
	require.NoError(t, st.ForceWriteObject(context.Background(), fxrates.S3Key, raw))
}

func storedRates(eur float64) fxrates.Rates {
	return fxrates.Rates{
		Base:              "USD",
		Rates:             map[string]float64{"USD": 1, "EUR": eur},
		ProviderUpdatedAt: fxProviderUpdated,
		SyncedAt:          fxSynced,
	}
}

// ratesFrom requires a 200 response and returns its rates map.
func ratesFrom(t *testing.T, router http.Handler, path string, cookie *http.Cookie) map[string]float64 {
	t.Helper()
	rr := serve(router, http.MethodGet, path, "", cookie)
	require.Equal(t, http.StatusOK, rr.Code, "GET %s: %s", path, rr.Body.String())
	var resp struct {
		Rates map[string]float64 `json:"rates"`
	}
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	return resp.Rates
}

func TestFXAdmin_AdminGetsStoredValues(t *testing.T) {
	router, st := newFXAdminTestRouter(t)
	writeRates(t, st, storedRates(0.9))
	admin, _ := loginAs(t, router, "admin")

	rr := serve(router, http.MethodGet, fxAdminPath, "", admin)

	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	require.JSONEq(t, `{"base":"USD","rates":{"USD":1,"EUR":0.9},"providerUpdatedAt":"2026-12-23T00:02:00Z","syncedAt":"2026-12-23T06:00:00Z"}`, rr.Body.String())
}

func TestFXAdmin_NonAdminGets403(t *testing.T) {
	router, st := newFXAdminTestRouter(t)
	writeRates(t, st, storedRates(0.9))
	bob, _ := loginAs(t, router, "bob")

	rr := serve(router, http.MethodGet, fxAdminPath, "", bob)

	assert.Equal(t, http.StatusForbidden, rr.Code)
	assert.NotContains(t, rr.Body.String(), "rates")
	assert.NotContains(t, rr.Body.String(), "syncedAt")
}

func TestFXAdmin_NoSessionGets401(t *testing.T) {
	router, st := newFXAdminTestRouter(t)
	writeRates(t, st, storedRates(0.9))

	rr := serve(router, http.MethodGet, fxAdminPath, "", nil)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestFXAdmin_FileWithoutSyncedAtGivesNull(t *testing.T) {
	router, st := newFXAdminTestRouter(t)
	writeRawRates(t, st, []byte(`{"base":"USD","rates":{"USD":1},"providerUpdatedAt":"2026-12-23T00:02:00Z"}`))
	admin, _ := loginAs(t, router, "admin")

	rr := serve(router, http.MethodGet, fxAdminPath, "", admin)

	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&resp))
	require.Contains(t, resp, "syncedAt")
	assert.Nil(t, resp["syncedAt"])
}

func TestFXAdmin_MissingFileGives503(t *testing.T) {
	router, _ := newFXAdminTestRouter(t)
	admin, _ := loginAs(t, router, "admin")

	rr := serve(router, http.MethodGet, fxAdminPath, "", admin)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	require.JSONEq(t, `{"error":"exchange rates unavailable"}`, rr.Body.String())
}

func TestFXAdmin_CorruptFileGives503(t *testing.T) {
	router, st := newFXAdminTestRouter(t)
	writeRawRates(t, st, []byte(`not json`))
	admin, _ := loginAs(t, router, "admin")

	rr := serve(router, http.MethodGet, fxAdminPath, "", admin)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
}

func TestFXAdmin_ReturnsFileNewerThanCache(t *testing.T) {
	router, st := newFXAdminTestRouter(t)
	writeRates(t, st, storedRates(0.9))
	admin, _ := loginAs(t, router, "admin")
	require.Equal(t, 0.9, ratesFrom(t, router, "/api/currencies", admin)["EUR"]) // fills the cache

	writeRates(t, st, storedRates(0.5))

	assert.Equal(t, 0.5, ratesFrom(t, router, fxAdminPath, admin)["EUR"])
	assert.Equal(t, 0.9, ratesFrom(t, router, "/api/currencies", admin)["EUR"])
}
