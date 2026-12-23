// billsplit/internal/handler/auth.go
package handler

import (
	"errors"
	"net/http"

	"github.com/fergalhk-lab/apps/billsplit/internal/middleware"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"go.uber.org/zap"
)

func authConfigHandler(googleClientID string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"googleClientId": googleClientID})
	}
}

func setSessionCookie(w http.ResponseWriter, sess service.Session, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     middleware.SessionCookieName,
		Value:    sess.Token,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   secure,
		Path:     "/",
		MaxAge:   int(sess.ExpiresIn.Seconds()),
	})
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"id":       sess.Claims.UserID,
		"username": sess.Claims.Username,
		"isAdmin":  sess.Claims.IsAdmin,
	})
}

func googleLoginHandler(auth *service.AuthService, logger *zap.Logger, secureCookie bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Credential string `json:"credential"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		sess, err := auth.LoginWithGoogle(r.Context(), req.Credential)
		if err != nil {
			switch {
			case errors.Is(err, service.ErrInvalidToken):
				logger.Warn("google token rejected", zap.Error(err))
				writeError(w, http.StatusUnauthorized, "invalid google token")
			case errors.Is(err, service.ErrNotRegistered):
				writeError(w, http.StatusForbidden, "account not registered")
			default:
				logger.Error("google login failed", zap.Error(err))
				writeError(w, http.StatusInternalServerError, "login failed")
			}
			return
		}
		setSessionCookie(w, sess, secureCookie)
	}
}

func authRegisterHandler(auth *service.AuthService, logger *zap.Logger, secureCookie bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Credential string `json:"credential"`
			Username   string `json:"username"`
			InviteCode string `json:"inviteCode"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		sess, err := auth.RegisterWithGoogle(r.Context(), req.Credential, req.Username, req.InviteCode)
		if err != nil {
			switch {
			case errors.Is(err, service.ErrInvalidToken):
				logger.Warn("google token rejected", zap.Error(err))
				writeError(w, http.StatusUnauthorized, "invalid google token")
			case errors.Is(err, service.ErrInvalidInvite), errors.Is(err, service.ErrInvalidUsername):
				writeError(w, http.StatusBadRequest, err.Error())
			case errors.Is(err, service.ErrUsernameTaken), errors.Is(err, service.ErrGoogleAccountTaken):
				writeError(w, http.StatusConflict, err.Error())
			default:
				logger.Error("registration failed", zap.Error(err))
				writeError(w, http.StatusInternalServerError, "registration failed")
			}
			return
		}
		setSessionCookie(w, sess, secureCookie)
	}
}

func authLogoutHandler(secureCookie bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{
			Name:     middleware.SessionCookieName,
			Value:    "",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
			Secure:   secureCookie,
			Path:     "/",
			MaxAge:   -1,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}

func listUsersHandler(auth *service.AuthService, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		users, err := auth.ListUsers(r.Context())
		if err != nil {
			logger.Error("list users failed", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "failed to list users")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"users": users})
	}
}
