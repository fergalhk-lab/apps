package main

import (
	"testing"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var idMap = map[string]string{"alice": "id-a", "bob": "id-b"}

func eur(n int64) money.Money { return money.New(n, "EUR") }

func sampleGroup() domain.Group {
	return domain.Group{
		Name: "Trip", Currency: "EUR", Members: []string{"alice", "bob"},
		Events: []domain.Event{
			{ID: "e1", Type: domain.EventTypeExpense, CreatedBy: "alice", PaidBy: "bob", Amount: eur(1000),
				Splits: map[string]money.Money{"alice": eur(400), "bob": eur(600)}},
			{ID: "e2", Type: domain.EventTypeReversal, CreatedBy: "bob", ReversedEventID: "e1"},
			{ID: "e3", Type: domain.EventTypeSettlement, CreatedBy: "alice", From: "alice", To: "bob", Amount: eur(300)},
		},
	}
}

func TestMigrateGroup_RewritesAllUserReferences(t *testing.T) {
	got, err := migrateGroup(sampleGroup(), idMap)
	require.NoError(t, err)

	assert.Equal(t, []string{"id-a", "id-b"}, got.Members)
	assert.Equal(t, "id-a", got.Events[0].CreatedBy)
	assert.Equal(t, "id-b", got.Events[0].PaidBy)
	assert.Equal(t, map[string]money.Money{"id-a": eur(400), "id-b": eur(600)}, got.Events[0].Splits)
	assert.Equal(t, "id-b", got.Events[1].CreatedBy)
	assert.Equal(t, "e1", got.Events[1].ReversedEventID)
	assert.Empty(t, got.Events[1].PaidBy)
	assert.Equal(t, "id-a", got.Events[2].From)
	assert.Equal(t, "id-b", got.Events[2].To)

	before, err := domain.ComputeBalances(sampleGroup())
	require.NoError(t, err)
	after, err := domain.ComputeBalances(got)
	require.NoError(t, err)
	assert.Equal(t, before["alice"], after["id-a"])
	assert.Equal(t, before["bob"], after["id-b"])
}

func TestMigrateGroup_IsIdempotent(t *testing.T) {
	once, err := migrateGroup(sampleGroup(), idMap)
	require.NoError(t, err)
	twice, err := migrateGroup(once, idMap)
	require.NoError(t, err)
	assert.Equal(t, once, twice)
}

func TestMigrateGroup_UnknownUser(t *testing.T) {
	g := sampleGroup()
	g.Events[0].Splits = map[string]money.Money{"alice": eur(400), "carol": eur(600)}
	_, err := migrateGroup(g, idMap)
	require.ErrorContains(t, err, `unknown user "carol"`)
}

func TestMigrateGroup_DoesNotChangeInput(t *testing.T) {
	g := sampleGroup()
	_, err := migrateGroup(g, idMap)
	require.NoError(t, err)
	assert.Equal(t, sampleGroup(), g)
}

func TestAssignIDs_PrefersExistingThenResumeThenNew(t *testing.T) {
	users := []domain.User{{ID: "kept", Username: "alice"}, {Username: "bob"}, {Username: "carol"}}
	got, err := assignIDs(users, map[string]string{"bob": "resumed"}, func() string { return "new" })
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"alice": "kept", "bob": "resumed", "carol": "new"}, got)
}

func TestAssignIDs_DuplicateUsername(t *testing.T) {
	_, err := assignIDs([]domain.User{{Username: "alice"}, {Username: "alice"}}, nil, func() string { return "x" })
	require.ErrorContains(t, err, "duplicate username")
}

func TestMigrateUsers_SetsIDsAndKeepsOtherFields(t *testing.T) {
	ud := domain.UsersData{
		Users:   []domain.User{{Username: "alice", GroupIDs: []string{"g1"}, IsAdmin: true, GoogleSub: "s"}},
		Invites: []domain.Invite{{Code: "c", Used: true}},
	}
	got := migrateUsers(ud, idMap)
	assert.Equal(t, domain.User{ID: "id-a", Username: "alice", GroupIDs: []string{"g1"}, IsAdmin: true, GoogleSub: "s"}, got.Users[0])
	assert.Equal(t, ud.Invites, got.Invites)
}

func TestMigrateGroup_CollidingSplitKeys(t *testing.T) {
	g := sampleGroup()
	g.Events[0].Splits = map[string]money.Money{"alice": eur(400), "id-a": eur(600)}
	_, err := migrateGroup(g, idMap)
	require.ErrorContains(t, err, "duplicate split key")
}
