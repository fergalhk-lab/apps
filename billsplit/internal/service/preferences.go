// billsplit/internal/service/preferences.go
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

var (
	ErrNotGroupMember = errors.New("not a member of group")
	ErrUserNotFound   = errors.New("user not found")
)

// UserPreferences holds a user's own preferences, as exposed by the API.
type UserPreferences struct {
	FavouriteGroupID string `json:"favouriteGroupID"`
}

type PreferencesService struct {
	store  store.Store
	logger *zap.Logger
}

func NewPreferencesService(s store.Store, logger *zap.Logger) *PreferencesService {
	return &PreferencesService{store: s, logger: logger.Named("service.preferences")}
}

// GetPreferences returns the preferences of the user with that ID.
func (ps *PreferencesService) GetPreferences(ctx context.Context, userID string) (UserPreferences, error) {
	data, _, err := ps.store.ReadObject(ctx, usersKey)
	if errors.Is(err, store.ErrNotFound) {
		return UserPreferences{}, ErrUserNotFound
	}
	if err != nil {
		return UserPreferences{}, err
	}
	var ud domain.UsersData
	if err := json.Unmarshal(data, &ud); err != nil {
		return UserPreferences{}, fmt.Errorf("corrupt users data: %w", err)
	}
	for _, u := range ud.Users {
		if u.ID == userID {
			return UserPreferences{FavouriteGroupID: u.FavouriteGroupID}, nil
		}
	}
	return UserPreferences{}, ErrUserNotFound
}

// SetPreferences replaces the preferences of the user with that ID. An empty
// FavouriteGroupID clears the favourite; any other value must be a group the
// user belongs to.
func (ps *PreferencesService) SetPreferences(ctx context.Context, userID string, prefs UserPreferences) (UserPreferences, error) {
	err := withRetry(ctx, ps.store, usersKey, ps.logger, func(data []byte) ([]byte, error) {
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
		if prefs.FavouriteGroupID != "" && !slices.Contains(ud.Users[i].GroupIDs, prefs.FavouriteGroupID) {
			return nil, ErrNotGroupMember
		}
		ud.Users[i].FavouriteGroupID = prefs.FavouriteGroupID
		return json.Marshal(ud)
	})
	if err != nil {
		return UserPreferences{}, err
	}
	return prefs, nil
}
