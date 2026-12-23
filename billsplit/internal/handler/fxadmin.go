// billsplit/internal/handler/fxadmin.go
package handler

import (
	"net/http"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/fxrates"
	"go.uber.org/zap"
)

type fxAdminResponse struct {
	Base              string             `json:"base"`
	Rates             map[string]float64 `json:"rates"`
	ProviderUpdatedAt time.Time          `json:"providerUpdatedAt"`
	// SyncedAt is null when the stored file has no sync time.
	SyncedAt *time.Time `json:"syncedAt"`
}

// fxAdminHandler returns the stored exchange rates, bypassing the cache so that
// the result of the latest sync is visible.
func fxAdminHandler(cache *fxrates.Cache, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rates, err := cache.ReadFresh(r.Context())
		if err != nil {
			logger.Error("exchange rates unavailable", zap.Error(err))
			writeError(w, http.StatusServiceUnavailable, "exchange rates unavailable")
			return
		}
		resp := fxAdminResponse{
			Base:              rates.Base,
			Rates:             rates.Rates,
			ProviderUpdatedAt: rates.ProviderUpdatedAt,
		}
		if !rates.SyncedAt.IsZero() {
			resp.SyncedAt = &rates.SyncedAt
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
