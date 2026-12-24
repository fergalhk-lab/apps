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
		// A patch with no permission is a client error. Without this check, an
		// empty body succeeds and changes nothing.
		var req domain.PermissionsPatch
		if !decodeOrBadRequest(w, r, &req) {
			return
		}
		if req.IsEmpty() {
			writeError(w, http.StatusBadRequest, "at least one permission is required")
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

func setAdminHandler(users *service.UserService, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// A pointer lets the handler find a missing field. Without it, an empty
		// body removes the admin role.
		var req struct {
			IsAdmin *bool `json:"isAdmin"`
		}
		if !decodeOrBadRequest(w, r, &req) {
			return
		}
		if req.IsAdmin == nil {
			writeError(w, http.StatusBadRequest, "isAdmin is required")
			return
		}
		err := users.SetAdmin(r.Context(), middleware.UserIDFromCtx(r), r.PathValue("id"), *req.IsAdmin)
		if err != nil {
			switch {
			case errors.Is(err, service.ErrSelfAdminChange):
				writeError(w, http.StatusConflict, err.Error())
			case errors.Is(err, service.ErrNotAdmin):
				writeError(w, http.StatusForbidden, err.Error())
			case errors.Is(err, service.ErrUserNotFound):
				writeError(w, http.StatusNotFound, err.Error())
			default:
				logger.Error("set admin failed", zap.Error(err))
				writeError(w, http.StatusInternalServerError, "failed to set admin")
			}
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"isAdmin": *req.IsAdmin})
	}
}
