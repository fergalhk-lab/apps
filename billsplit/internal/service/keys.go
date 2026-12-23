// billsplit/internal/service/keys.go
package service

import (
	"context"
	"encoding/json"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
)

func groupKey(id string) string { return "groups/" + id + ".json" }

// decodeGroup parses a stored group. Nil data gives store.ErrNotFound.
func decodeGroup(data []byte) (domain.Group, error) {
	if data == nil {
		return domain.Group{}, store.ErrNotFound
	}
	var g domain.Group
	if err := json.Unmarshal(data, &g); err != nil {
		return domain.Group{}, err
	}
	return g, nil
}

// readGroup reads and parses the group with that ID.
func readGroup(ctx context.Context, s store.Store, id string) (domain.Group, error) {
	data, _, err := s.ReadObject(ctx, groupKey(id))
	if err != nil {
		return domain.Group{}, err
	}
	return decodeGroup(data)
}

func removeString(ss []string, s string) []string {
	out := make([]string, 0, len(ss))
	for _, v := range ss {
		if v != s {
			out = append(out, v)
		}
	}
	return out
}
