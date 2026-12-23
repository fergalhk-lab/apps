// billsplit/internal/service/authz.go
package service

import (
	"context"
	"errors"
	"slices"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
)

// AuthZService decides what a user can do. It reads permissions from the
// stored users, so a change applies at once.
type AuthZService struct {
	store store.Store
}

func NewAuthZService(s store.Store) *AuthZService {
	return &AuthZService{store: s}
}

// Invite reports whether the user can create invites. Admins always can.
// An unknown user cannot.
func (a *AuthZService) Invite(ctx context.Context, userID string) (bool, error) {
	u, ok, err := a.user(ctx, userID)
	if err != nil || !ok {
		return false, err
	}
	return u.IsAdmin || u.Permissions.Invite, nil
}

// ManageUsers reports whether the user can change other users' permissions.
// Only admins can. An unknown user cannot.
func (a *AuthZService) ManageUsers(ctx context.Context, userID string) (bool, error) {
	return a.isAdmin(ctx, userID)
}

// SetAdmin reports whether the user can set the admin role of other users.
// Only admins can. An unknown user cannot.
func (a *AuthZService) SetAdmin(ctx context.Context, userID string) (bool, error) {
	return a.isAdmin(ctx, userID)
}

// ManageFX reports whether the user can use the FX admin panel.
// Only admins can. An unknown user cannot.
func (a *AuthZService) ManageFX(ctx context.Context, userID string) (bool, error) {
	return a.isAdmin(ctx, userID)
}

// ManageGroups reports whether the user can use the group admin page.
// Only admins can. An unknown user cannot.
func (a *AuthZService) ManageGroups(ctx context.Context, userID string) (bool, error) {
	return a.isAdmin(ctx, userID)
}

// AccessGroup reports whether the user can use the group. Admins always can.
// Other users can only if they are members. An unknown user cannot.
func (a *AuthZService) AccessGroup(ctx context.Context, userID, groupID string) (bool, error) {
	u, ok, err := a.user(ctx, userID)
	if err != nil || !ok {
		return false, err
	}
	return u.IsAdmin || slices.Contains(u.GroupIDs, groupID), nil
}

// isAdmin reports whether the user is a stored admin.
func (a *AuthZService) isAdmin(ctx context.Context, userID string) (bool, error) {
	u, ok, err := a.user(ctx, userID)
	if err != nil || !ok {
		return false, err
	}
	return u.IsAdmin, nil
}

// user reads the stored user. It reports false for an unknown user and for
// an empty store.
func (a *AuthZService) user(ctx context.Context, userID string) (domain.User, bool, error) {
	ud, err := readUsers(ctx, a.store)
	if errors.Is(err, store.ErrNotFound) {
		return domain.User{}, false, nil
	}
	if err != nil {
		return domain.User{}, false, err
	}
	i := findUser(ud, userID)
	if i < 0 {
		return domain.User{}, false, nil
	}
	return ud.Users[i], true, nil
}
