// billsplit/internal/handler/router.go
package handler

import (
	"net/http"

	"github.com/fergalhk-lab/apps/billsplit/internal/fxrates"
	"github.com/fergalhk-lab/apps/billsplit/internal/middleware"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"go.uber.org/zap"
)

type Services struct {
	Auth        *service.AuthService
	Groups      *service.GroupService
	Expenses    *service.ExpenseService
	Settlements *service.SettlementService
	Invites     *service.InviteService
	FXRates     *fxrates.Cache
	Preferences *service.PreferencesService
	AuthZ       *service.AuthZService
	Users       *service.UserService
	// Inference is nil when expense image inference is not configured.
	Inference ExpenseInferrer
}

func NewRouter(svc Services, logger *zap.Logger, secureCookie bool, googleClientID string) http.Handler {
	logger = logger.Named("handler")
	mux := http.NewServeMux()

	// Auth (no JWT required)
	mux.HandleFunc("GET /api/auth/config", authConfigHandler(googleClientID))
	mux.HandleFunc("POST /api/auth/google", googleLoginHandler(svc.Auth, logger, secureCookie))
	mux.HandleFunc("POST /api/auth/register", authRegisterHandler(svc.Auth, logger, secureCookie))
	mux.HandleFunc("POST /api/auth/logout", authLogoutHandler(secureCookie))

	// Users
	mux.Handle("GET /api/users", middleware.RequireAuth(svc.Auth, http.HandlerFunc(listUsersHandler(svc.Auth, logger))))
	mux.Handle("GET /api/me", middleware.RequireAuth(svc.Auth, http.HandlerFunc(meHandler(svc.Users, logger))))
	mux.Handle("PATCH /api/users/{id}/permissions", middleware.RequirePermission(svc.Auth, svc.AuthZ.ManageUsers, logger, http.HandlerFunc(setPermissionsHandler(svc.Users, logger))))
	mux.Handle("PUT /api/users/{id}/admin", middleware.RequirePermission(svc.Auth, svc.AuthZ.SetAdmin, logger, http.HandlerFunc(setAdminHandler(svc.Users, logger))))

	// Preferences
	mux.Handle("PUT /api/preferences", middleware.RequireAuth(svc.Auth, http.HandlerFunc(putPreferencesHandler(svc.Preferences, logger))))

	// Groups
	mux.Handle("POST /api/groups", middleware.RequireAuth(svc.Auth, http.HandlerFunc(createGroupHandler(svc.Groups, logger))))
	mux.Handle("GET /api/groups", middleware.RequireAuth(svc.Auth, http.HandlerFunc(listGroupsHandler(svc.Groups, logger))))
	mux.Handle("GET /api/groups/{id}", middleware.RequireGroupAccess(svc.Auth, svc.AuthZ.AccessGroup, logger, http.HandlerFunc(getGroupHandler(svc.Groups, logger))))

	// Currencies
	mux.Handle("GET /api/currencies", middleware.RequireAuth(svc.Auth, http.HandlerFunc(currenciesHandler(svc.FXRates, logger))))

	// FX admin
	mux.Handle("GET /api/admin/fxrates", middleware.RequirePermission(svc.Auth, svc.AuthZ.ManageFX, logger, http.HandlerFunc(fxAdminHandler(svc.FXRates, logger))))

	// Group admin
	mux.Handle("GET /api/admin/groups", middleware.RequirePermission(svc.Auth, svc.AuthZ.ManageGroups, logger, http.HandlerFunc(listAllGroupsHandler(svc.Groups, logger))))

	// Expenses
	mux.Handle("POST /api/groups/{id}/expenses", middleware.RequireAuth(svc.Auth, http.HandlerFunc(addExpenseHandler(svc.Expenses, svc.Groups, svc.FXRates, logger))))
	mux.Handle("GET /api/groups/{id}/expenses", middleware.RequireGroupAccess(svc.Auth, svc.AuthZ.AccessGroup, logger, http.HandlerFunc(listEventsHandler(svc.Expenses, logger))))
	mux.Handle("DELETE /api/groups/{id}/expenses/{eventId}", middleware.RequireAuth(svc.Auth, http.HandlerFunc(cancelExpenseHandler(svc.Expenses))))

	// Inference
	mux.Handle("POST /api/inference/expense-image", middleware.RequireAuth(svc.Auth, http.HandlerFunc(expenseImageHandler(svc.Inference, svc.FXRates, logger))))

	// Settlements
	mux.Handle("POST /api/groups/{id}/settlements", middleware.RequireAuth(svc.Auth, http.HandlerFunc(addSettlementHandler(svc.Settlements))))

	// Leave group
	mux.Handle("DELETE /api/groups/{id}/members/{userId}", middleware.RequireAuth(svc.Auth, http.HandlerFunc(leaveGroupHandler(svc.Groups))))

	// Delete group
	mux.Handle("DELETE /api/groups/{id}", middleware.RequireGroupAccess(svc.Auth, svc.AuthZ.AccessGroup, logger, http.HandlerFunc(deleteGroupHandler(svc.Groups, logger))))

	// Invites
	mux.Handle("POST /api/invites", middleware.RequirePermission(svc.Auth, svc.AuthZ.Invite, logger, http.HandlerFunc(generateInviteHandler(svc.Invites, logger))))

	return mux
}
