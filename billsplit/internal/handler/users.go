// billsplit/internal/handler/users.go
package handler

import (
	"errors"
	"net/http"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/middleware"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"go.uber.org/zap"
)

func meHandler(users *service.UserService, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		profile, err := users.Me(r.Context(), middleware.UserIDFromCtx(r))
		if err != nil {
			if errors.Is(err, service.ErrUserNotFound) {
				writeError(w, http.StatusNotFound, err.Error())
				return
			}
			logger.Error("get profile failed", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "failed to get profile")
			return
		}
		writeJSON(w, http.StatusOK, profile)
	}
}

func setPermissionsHandler(users *service.UserService, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.Permissions
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		permissions, err := users.SetPermissions(r.Context(), r.PathValue("id"), req)
		if err != nil {
			if errors.Is(err, service.ErrUserNotFound) {
				writeError(w, http.StatusNotFound, err.Error())
				return
			}
			logger.Error("set permissions failed", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "failed to set permissions")
			return
		}
		writeJSON(w, http.StatusOK, permissions)
	}
}
