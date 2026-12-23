package main

import (
	"fmt"
	"maps"
	"slices"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
)

// assignIDs returns a username to user ID map. A user keeps the ID it already
// has, else takes the one in resume, else gets a new one.
func assignIDs(users []domain.User, resume map[string]string, newID func() string) (map[string]string, error) {
	idMap := make(map[string]string, len(users))
	for _, u := range users {
		if _, ok := idMap[u.Username]; ok {
			return nil, fmt.Errorf("duplicate username %q", u.Username)
		}
		id := u.ID
		if id == "" {
			id = resume[u.Username]
		}
		if id == "" {
			id = newID()
		}
		idMap[u.Username] = id
	}
	return idMap, nil
}

// migrateUsers returns a copy of ud with each user's ID set from idMap.
func migrateUsers(ud domain.UsersData, idMap map[string]string) domain.UsersData {
	ud.Users = slices.Clone(ud.Users)
	for i := range ud.Users {
		ud.Users[i].ID = idMap[ud.Users[i].Username]
	}
	return ud
}

// migrateGroup returns a copy of g with each username replaced by its user ID.
// Values that are already IDs are kept, so it is safe to run more than once.
func migrateGroup(g domain.Group, idMap map[string]string) (domain.Group, error) {
	ids := slices.Collect(maps.Values(idMap))

	var err error
	lookup := func(v string) string {
		if v == "" {
			return ""
		}
		if id, ok := idMap[v]; ok {
			return id
		}
		if !slices.Contains(ids, v) && err == nil {
			err = fmt.Errorf("unknown user %q", v)
		}
		return v
	}

	g.Members = slices.Clone(g.Members)
	for i, m := range g.Members {
		g.Members[i] = lookup(m)
	}

	g.Events = slices.Clone(g.Events)
	for i := range g.Events {
		e := &g.Events[i]
		e.CreatedBy = lookup(e.CreatedBy)
		e.PaidBy = lookup(e.PaidBy)
		e.From = lookup(e.From)
		e.To = lookup(e.To)
		if e.Splits != nil {
			splits := make(map[string]money.Money, len(e.Splits))
			for user, amount := range e.Splits {
				id := lookup(user)
				if _, ok := splits[id]; ok && err == nil {
					err = fmt.Errorf("event %q: duplicate split key %q", e.ID, id)
				}
				splits[id] = amount
			}
			e.Splits = splits
		}
	}

	if err != nil {
		return domain.Group{}, err
	}
	return g, nil
}
