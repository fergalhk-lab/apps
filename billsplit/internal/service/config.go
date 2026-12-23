// billsplit/internal/service/config.go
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

// UserConfig holds a user's own preferences, as exposed by the API.
type UserConfig struct {
	FavouriteGroupID string `json:"favouriteGroupID"`
}

type ConfigService struct {
	store  store.Store
	logger *zap.Logger
}

func NewConfigService(s store.Store, logger *zap.Logger) *ConfigService {
	return &ConfigService{store: s, logger: logger.Named("service.config")}
}

// GetConfig returns the preferences of the user with that ID.
func (cs *ConfigService) GetConfig(ctx context.Context, userID string) (UserConfig, error) {
	data, _, err := cs.store.ReadObject(ctx, usersKey)
	if errors.Is(err, store.ErrNotFound) {
		return UserConfig{}, ErrUserNotFound
	}
	if err != nil {
		return UserConfig{}, err
	}
	var ud domain.UsersData
	if err := json.Unmarshal(data, &ud); err != nil {
		return UserConfig{}, fmt.Errorf("corrupt users data: %w", err)
	}
	for _, u := range ud.Users {
		if u.ID == userID {
			return UserConfig{FavouriteGroupID: u.FavouriteGroupID}, nil
		}
	}
	return UserConfig{}, ErrUserNotFound
}

// SetConfig replaces the preferences of the user with that ID. An empty
// FavouriteGroupID clears the favourite; any other value must be a group the
// user belongs to.
func (cs *ConfigService) SetConfig(ctx context.Context, userID string, cfg UserConfig) (UserConfig, error) {
	err := withRetry(ctx, cs.store, usersKey, cs.logger, func(data []byte) ([]byte, error) {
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
		if cfg.FavouriteGroupID != "" && !slices.Contains(ud.Users[i].GroupIDs, cfg.FavouriteGroupID) {
			return nil, ErrNotGroupMember
		}
		ud.Users[i].FavouriteGroupID = cfg.FavouriteGroupID
		return json.Marshal(ud)
	})
	if err != nil {
		return UserConfig{}, err
	}
	return cfg, nil
}
