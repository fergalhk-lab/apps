// billsplit/internal/service/authz.go
package service

import (
	"context"
	"errors"
	"slices"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
)

// Capabilities lists the actions that a user can take.
type Capabilities struct {
	Invite       bool `json:"invite"`
	ManageUsers  bool `json:"manageUsers"`
	SetAdmin     bool `json:"setAdmin"`
	ManageFX     bool `json:"manageFX"`
	ManageGroups bool `json:"manageGroups"`
}

// capabilitiesOf applies the permission rules to a user. Admins can take every
// action. Other users can create invites or use the FX admin panel only if they
// have that permission.
func capabilitiesOf(u domain.User) Capabilities {
	return Capabilities{
		Invite:       u.IsAdmin || u.Permissions.Invite,
		ManageUsers:  u.IsAdmin,
		SetAdmin:     u.IsAdmin,
		ManageFX:     u.IsAdmin || u.Permissions.ManageFX,
		ManageGroups: u.IsAdmin,
	}
}

// AuthZService decides what a user can do. It reads permissions from the
// stored users, so a change applies at once.
type AuthZService struct {
	store store.Store
}

func NewAuthZService(s store.Store) *AuthZService {
	return &AuthZService{store: s}
}

// Invite reports whether the user can create invites.
// An unknown user cannot.
func (a *AuthZService) Invite(ctx context.Context, userID string) (bool, error) {
	c, err := a.capabilities(ctx, userID)
	return c.Invite, err
}

// ManageUsers reports whether the user can change other users' permissions.
// An unknown user cannot.
func (a *AuthZService) ManageUsers(ctx context.Context, userID string) (bool, error) {
	c, err := a.capabilities(ctx, userID)
	return c.ManageUsers, err
}

// SetAdmin reports whether the user can set the admin role of other users.
// An unknown user cannot.
func (a *AuthZService) SetAdmin(ctx context.Context, userID string) (bool, error) {
	c, err := a.capabilities(ctx, userID)
	return c.SetAdmin, err
}

// ManageFX reports whether the user can use the FX admin panel.
// An unknown user cannot.
func (a *AuthZService) ManageFX(ctx context.Context, userID string) (bool, error) {
	c, err := a.capabilities(ctx, userID)
	return c.ManageFX, err
}

// ManageGroups reports whether the user can use the group admin page.
// An unknown user cannot.
func (a *AuthZService) ManageGroups(ctx context.Context, userID string) (bool, error) {
	c, err := a.capabilities(ctx, userID)
	return c.ManageGroups, err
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

// capabilities returns the capabilities of the stored user. An unknown user
// has none.
func (a *AuthZService) capabilities(ctx context.Context, userID string) (Capabilities, error) {
	u, ok, err := a.user(ctx, userID)
	if err != nil || !ok {
		return Capabilities{}, err
	}
	return capabilitiesOf(u), nil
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
