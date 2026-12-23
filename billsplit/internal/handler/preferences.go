// billsplit/internal/handler/preferences.go
package handler

import (
	"errors"
	"net/http"

	"github.com/fergalhk-lab/apps/billsplit/internal/middleware"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"go.uber.org/zap"
)

func putPreferencesHandler(prefs *service.PreferencesService, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req service.UserPreferences
		if !decodeOrBadRequest(w, r, &req) {
			return
		}
		userPrefs, err := prefs.SetPreferences(r.Context(), middleware.UserIDFromCtx(r), req)
		if err != nil {
			if errors.Is(err, service.ErrNotGroupMember) {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			logger.Error("update preferences failed", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "failed to update preferences")
			return
		}
		writeJSON(w, http.StatusOK, userPrefs)
	}
}
