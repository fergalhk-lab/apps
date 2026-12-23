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
	data, _, err := a.store.ReadObject(ctx, usersKey)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var ud domain.UsersData
	if err := json.Unmarshal(data, &ud); err != nil {
		return false, fmt.Errorf("corrupt users data: %w", err)
	}
	for _, u := range ud.Users {
		if u.ID == userID {
			return u.IsAdmin || u.Permissions.Invite, nil
		}
	}
	return false, nil
}
