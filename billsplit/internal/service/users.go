// billsplit/internal/service/users.go
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"go.uber.org/zap"
)

// Profile is a user's own view of their account, as exposed by the API.
type Profile struct {
	ID          string             `json:"id"`
	Username    string             `json:"username"`
	IsAdmin     bool               `json:"isAdmin"`
	Permissions domain.Permissions `json:"permissions"`
	Preferences UserPreferences    `json:"preferences"`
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
	data, _, err := us.store.ReadObject(ctx, usersKey)
	if errors.Is(err, store.ErrNotFound) {
		return Profile{}, ErrUserNotFound
	}
	if err != nil {
		return Profile{}, err
	}
	var ud domain.UsersData
	if err := json.Unmarshal(data, &ud); err != nil {
		return Profile{}, fmt.Errorf("corrupt users data: %w", err)
	}
	for _, u := range ud.Users {
		if u.ID == userID {
			return Profile{
				ID:          u.ID,
				Username:    u.Username,
				IsAdmin:     u.IsAdmin,
				Permissions: u.Permissions,
				Preferences: UserPreferences{FavouriteGroupID: u.FavouriteGroupID},
			}, nil
		}
	}
	return Profile{}, ErrUserNotFound
}

// SetPermissions replaces the permissions of the user with that ID.
func (us *UserService) SetPermissions(ctx context.Context, userID string, p domain.Permissions) (domain.Permissions, error) {
	err := withRetry(ctx, us.store, usersKey, us.logger, func(data []byte) ([]byte, error) {
		if data == nil {
			return nil, ErrUserNotFound
		}
		var ud domain.UsersData
		if err := json.Unmarshal(data, &ud); err != nil {
			return nil, fmt.Errorf("corrupt users data: %w", err)
		}
		i := slices.IndexFunc(ud.Users, func(u domain.User) bool { return u.ID == userID })
		if i < 0 {
			return nil, ErrUserNotFound
		}
		ud.Users[i].Permissions = p
		return json.Marshal(ud)
	})
	if err != nil {
		return domain.Permissions{}, err
	}
	return p, nil
}
