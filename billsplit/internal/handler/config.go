// billsplit/internal/handler/config.go
package handler

import (
	"errors"
	"net/http"

	"github.com/fergalhk-lab/apps/billsplit/internal/middleware"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"go.uber.org/zap"
)

func getConfigHandler(cfg *service.ConfigService, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userCfg, err := cfg.GetConfig(r.Context(), middleware.UserIDFromCtx(r))
		if err != nil {
			logger.Error("get config failed", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "failed to get config")
			return
		}
		writeJSON(w, http.StatusOK, userCfg)
	}
}

func putConfigHandler(cfg *service.ConfigService, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req service.UserConfig
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		userCfg, err := cfg.SetConfig(r.Context(), middleware.UserIDFromCtx(r), req)
		if err != nil {
			if errors.Is(err, service.ErrNotGroupMember) {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			logger.Error("update config failed", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "failed to update config")
			return
		}
		writeJSON(w, http.StatusOK, userCfg)
	}
}
