// billsplit/internal/handler/invites.go
package handler

import (
	"net/http"

	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"go.uber.org/zap"
)

// generateInviteHandler creates an invite for a normal user. It ignores the
// request body, so a caller cannot ask for an admin invite.
func generateInviteHandler(invites *service.InviteService, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code, err := invites.GenerateInvite(r.Context(), false)
		if err != nil {
			logger.Error("generate invite failed", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "failed to generate invite")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"code": code})
	}
}
