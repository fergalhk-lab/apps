package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
)

// decodeUsers parses the stored users. Nil data gives an empty value.
func decodeUsers(data []byte) (domain.UsersData, error) {
	if data == nil {
		return domain.UsersData{}, nil
	}
	var ud domain.UsersData
	if err := json.Unmarshal(data, &ud); err != nil {
		return domain.UsersData{}, fmt.Errorf("corrupt users data: %w", err)
	}
	return ud, nil
}

// readUsers reads and parses the stored users. It returns store.ErrNotFound
// when no users are stored.
func readUsers(ctx context.Context, s store.Store) (domain.UsersData, error) {
	data, _, err := s.ReadObject(ctx, usersKey)
	if err != nil {
		return domain.UsersData{}, err
	}
	return decodeUsers(data)
}

// findUser returns the index of the user with that ID, or -1.
func findUser(ud domain.UsersData, id string) int {
	return slices.IndexFunc(ud.Users, func(u domain.User) bool { return u.ID == id })
}
