// billsplit/internal/service/users.go
package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"go.uber.org/zap"
)

var (
	// ErrSelfAdminChange means that a user tried to change their own admin role.
	ErrSelfAdminChange = errors.New("cannot change your own admin role")
	// ErrNotAdmin means that a user who is not an admin tried to change an
	// admin role.
	ErrNotAdmin = errors.New("only an admin can change the admin role")
)

// Profile is a user's own view of their account, as exposed by the API.
type Profile struct {
	ID           string             `json:"id"`
	Username     string             `json:"username"`
	IsAdmin      bool               `json:"isAdmin"`
	Permissions  domain.Permissions `json:"permissions"`
	Capabilities Capabilities       `json:"capabilities"`
	Preferences  UserPreferences    `json:"preferences"`
}

type UserService struct {
	store  store.Store
	logger *zap.Logger
}

func NewUserService(s store.Store, logger *zap.Logger) *UserService {
	return &UserService{store: s, logger: logger.Named("service.users")}
}

// Me returns the profile of the user with that ID.
func (us *UserService) Me(ctx context.Context, userID string) (Profile, error) {
	ud, err := readUsers(ctx, us.store)
	if errors.Is(err, store.ErrNotFound) {
		return Profile{}, ErrUserNotFound
	}
	if err != nil {
		return Profile{}, err
	}
	i := findUser(ud, userID)
	if i < 0 {
		return Profile{}, ErrUserNotFound
	}
	u := ud.Users[i]
	return Profile{
		ID:           u.ID,
		Username:     u.Username,
		IsAdmin:      u.IsAdmin,
		Permissions:  u.Permissions,
		Capabilities: capabilitiesOf(u),
		Preferences:  UserPreferences{FavouriteGroupID: u.FavouriteGroupID},
	}, nil
}

// SetPermissions merges the patch into the permissions of the user with that ID.
// It returns the stored result.
func (us *UserService) SetPermissions(ctx context.Context, userID string, p domain.PermissionsPatch) (domain.Permissions, error) {
	var merged domain.Permissions
	err := withRetry(ctx, us.store, usersKey, us.logger, func(data []byte) ([]byte, error) {
		if data == nil {
			return nil, ErrUserNotFound
		}
		ud, err := decodeUsers(data)
		if err != nil {
			return nil, err
		}
		i := findUser(ud, userID)
		if i < 0 {
			return nil, ErrUserNotFound
		}
		merged = p.Apply(ud.Users[i].Permissions)
		ud.Users[i].Permissions = merged
		return json.Marshal(ud)
	})
	if err != nil {
		return domain.Permissions{}, err
	}
	return merged, nil
}

// SetAdmin grants or removes the admin role of the target user. The actor
// must be an admin. A user cannot change their own admin role.
func (us *UserService) SetAdmin(ctx context.Context, actorID, targetID string, isAdmin bool) error {
	if actorID == targetID {
		return ErrSelfAdminChange
	}
	return withRetry(ctx, us.store, usersKey, us.logger, func(data []byte) ([]byte, error) {
		if data == nil {
			return nil, ErrUserNotFound
		}
		ud, err := decodeUsers(data)
		if err != nil {
			return nil, err
		}
		// Check the actor on each attempt. A concurrent write can remove the
		// admin role of the actor.
		actor := findUser(ud, actorID)
		if actor < 0 || !capabilitiesOf(ud.Users[actor]).SetAdmin {
			return nil, ErrNotAdmin
		}
		target := findUser(ud, targetID)
		if target < 0 {
			return nil, ErrUserNotFound
		}
		ud.Users[target].IsAdmin = isAdmin
		return json.Marshal(ud)
	})
}
