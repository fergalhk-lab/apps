// billsplit/internal/service/authz.go
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"go.uber.org/zap"
)

// AuthZService decides what a user can do.
type AuthZService interface {
	// Invite reports whether the user can create invites.
	Invite(ctx context.Context, userID string) (bool, error)
	// ManageUsers reports whether the user can change other users' permissions.
	ManageUsers(ctx context.Context, userID string) (bool, error)
	// ManageFX reports whether the user can use the FX admin panel.
	ManageFX(ctx context.Context, userID string) (bool, error)
}

// StoreAuthZ reads permissions from the stored users, so a change applies at once.
type StoreAuthZ struct {
	store  store.Store
	logger *zap.Logger
}

var _ AuthZService = (*StoreAuthZ)(nil)

func NewAuthZService(s store.Store, logger *zap.Logger) *StoreAuthZ {
	return &StoreAuthZ{store: s, logger: logger.Named("service.authz")}
}

// Invite reports whether the user can create invites. Admins always can.
// An unknown user cannot.
func (a *StoreAuthZ) Invite(ctx context.Context, userID string) (bool, error) {
	u, ok, err := a.user(ctx, userID)
	if err != nil || !ok {
		return false, err
	}
	return u.IsAdmin || u.Permissions.Invite, nil
}

// ManageUsers reports whether the user can change other users' permissions.
// Only admins can. An unknown user cannot.
func (a *StoreAuthZ) ManageUsers(ctx context.Context, userID string) (bool, error) {
	return a.isAdmin(ctx, userID)
}

// ManageFX reports whether the user can use the FX admin panel.
// Only admins can. An unknown user cannot.
func (a *StoreAuthZ) ManageFX(ctx context.Context, userID string) (bool, error) {
	return a.isAdmin(ctx, userID)
}

// isAdmin reports whether the user is a stored admin.
func (a *StoreAuthZ) isAdmin(ctx context.Context, userID string) (bool, error) {
	u, ok, err := a.user(ctx, userID)
	if err != nil || !ok {
		return false, err
	}
	return u.IsAdmin, nil
}

// user reads the stored user. It reports false for an unknown user and for
// an empty store.
func (a *StoreAuthZ) user(ctx context.Context, userID string) (domain.User, bool, error) {
	data, _, err := a.store.ReadObject(ctx, usersKey)
	if errors.Is(err, store.ErrNotFound) {
		return domain.User{}, false, nil
	}
	if err != nil {
		return domain.User{}, false, err
	}
	var ud domain.UsersData
	if err := json.Unmarshal(data, &ud); err != nil {
		return domain.User{}, false, fmt.Errorf("corrupt users data: %w", err)
	}
	for _, u := range ud.Users {
		if u.ID == userID {
			return u, true, nil
		}
	}
	return domain.User{}, false, nil
}
