// billsplit/internal/middleware/auth.go
package middleware

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"go.uber.org/zap"
)

type contextKey string

const (
	ctxUserID         contextKey = "userID"
	SessionCookieName            = "session"
)

func UserIDFromCtx(r *http.Request) string {
	v, _ := r.Context().Value(ctxUserID).(string)
	return v
}

func RequireAuth(auth *service.AuthService, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(SessionCookieName)
		if err != nil {
			WriteError(w, http.StatusUnauthorized, "missing session cookie")
			return
		}
		claims, err := auth.VerifyToken(cookie.Value)
		if err != nil {
			WriteError(w, http.StatusUnauthorized, "invalid token")
			return
		}
		ctx := context.WithValue(r.Context(), ctxUserID, claims.UserID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// PermissionCheck reports whether the user can take an action.
type PermissionCheck func(ctx context.Context, userID string) (bool, error)

// RequirePermission lets a signed-in user through only if check allows it.
func RequirePermission(auth *service.AuthService, check PermissionCheck, logger *zap.Logger, next http.Handler) http.Handler {
	logger = logger.Named("middleware.permission")
	return RequireAuth(auth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := UserIDFromCtx(r)
		allowed, err := check(r.Context(), userID)
		if err != nil {
			logger.Error("permission check failed", zap.String("userID", userID), zap.Error(err))
			WriteError(w, http.StatusInternalServerError, "permission check failed")
			return
		}
		if !allowed {
			WriteError(w, http.StatusForbidden, "permission denied")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// WriteError writes msg as a JSON error body with that status.
func WriteError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
