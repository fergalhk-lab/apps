// billsplit/internal/domain/types.go
package domain

import (
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
)

// Permissions lists the extra actions an admin lets a user take.
type Permissions struct {
	Invite   bool `json:"invite"`
	ManageFX bool `json:"manageFX"`
}

// PermissionsPatch is a change to a user's Permissions. A nil field means
// "do not change".
type PermissionsPatch struct {
	Invite   *bool `json:"invite"`
	ManageFX *bool `json:"manageFX"`
}

// IsEmpty reports whether the patch changes nothing.
func (p PermissionsPatch) IsEmpty() bool {
	return p.Invite == nil && p.ManageFX == nil
}

// Apply returns a copy of to with the changes in the patch.
func (p PermissionsPatch) Apply(to Permissions) Permissions {
	if p.Invite != nil {
		to.Invite = *p.Invite
	}
	if p.ManageFX != nil {
		to.ManageFX = *p.ManageFX
	}
	return to
}

type User struct {
	ID               string   `json:"id"`
	Username         string   `json:"username"`
	GroupIDs         []string `json:"groupIds"`
	IsAdmin          bool     `json:"isAdmin"`
	GoogleSub        string   `json:"googleSub,omitempty"`
	GoogleEmail      string   `json:"googleEmail,omitempty"`
	FavouriteGroupID string   `json:"favouriteGroupId,omitempty"`

	Permissions Permissions `json:"permissions"`
}

type Invite struct {
	Code    string `json:"code"`
	Used    bool   `json:"used"`
	IsAdmin bool   `json:"isAdmin"`
}

// UsersData is the root object stored at users.json.
type UsersData struct {
	Users   []User   `json:"users"`
	Invites []Invite `json:"invites"`
}

// Member is a group member as returned by the API.
type Member struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

// UserSummary is the public representation of a user returned by the API.
type UserSummary struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	IsAdmin  bool   `json:"isAdmin"`

	Permissions Permissions `json:"permissions"`
}

type EventType string

const (
	EventTypeExpense    EventType = "expense"
	EventTypeReversal   EventType = "reversal"
	EventTypeSettlement EventType = "settlement"
)

type Event struct {
	ID        string    `json:"id"`
	Type      EventType `json:"type"`
	CreatedAt time.Time `json:"createdAt"`
	CreatedBy string    `json:"createdBy"`

	// expense fields; Amount is also used by settlements
	Description string                 `json:"description,omitempty"`
	Amount      money.Money            `json:"amount,omitzero"`
	PaidBy      string                 `json:"paidBy,omitempty"`
	Splits      map[string]money.Money `json:"splits,omitempty"`
	// OriginalExpense is the pre-conversion amount of an expense entered in a
	// currency other than the group's.
	OriginalExpense *money.Money `json:"originalExpense,omitempty"`

	// reversal fields
	ReversedEventID string `json:"reversedEventId,omitempty"`

	// settlement fields
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// Group is stored at groups/{id}.json.
type Group struct {
	Name     string   `json:"name"`
	Members  []string `json:"members"`
	Currency string   `json:"currency"`
	Events   []Event  `json:"events"`
}

// Settlement represents a single payment that would resolve outstanding debts.
type Settlement struct {
	From   string      `json:"from"`
	To     string      `json:"to"`
	Amount money.Money `json:"amount"`
}
