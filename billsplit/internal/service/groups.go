// billsplit/internal/service/groups.go
package service

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
)

// errUsersMissing is returned when an update needs users.json and it is absent.
var errUsersMissing = errors.New("users.json not found")

var ErrUnknownMembers = errors.New("one or more members not found")
var ErrDuplicateMembers = errors.New("duplicate members")
var ErrOutstandingBalances = errors.New("group has outstanding balances")
var ErrInvalidCurrency = errors.New("invalid currency code")

type GroupSummary struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Currency   string      `json:"currency"`
	NetBalance money.Money `json:"netBalance"`
}

// AdminGroupSummary is one row of the admin list of groups.
type AdminGroupSummary struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Currency string          `json:"currency"`
	Members  []domain.Member `json:"members"`
}

type GroupDetail struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Members     []domain.Member        `json:"members"`
	Currency    string                 `json:"currency"`
	Balances    map[string]money.Money `json:"balances"`
	Settlements []domain.Settlement    `json:"settlements"`
}

type GroupService struct {
	store  store.Store
	logger *zap.Logger
}

func NewGroupService(s store.Store, logger *zap.Logger) *GroupService {
	return &GroupService{store: s, logger: logger.Named("service.groups")}
}

func (gs *GroupService) CreateGroup(ctx context.Context, creatorID, name, currency string, otherMemberIDs []string) (string, error) {
	if !money.ValidCurrency(currency) {
		return "", fmt.Errorf("%w %q", ErrInvalidCurrency, currency)
	}

	allMembers := append([]string{creatorID}, otherMemberIDs...)

	if err := validateNoDuplicates(allMembers); err != nil {
		return "", err
	}

	// Validate all members exist
	if err := gs.validateMembersExist(ctx, allMembers); err != nil {
		return "", err
	}

	groupID := uuid.New().String()
	group := domain.Group{
		Name:     name,
		Members:  allMembers,
		Currency: currency,
		Events:   []domain.Event{},
	}

	// Write group object first, then update users.json.
	// Note: these two writes are not atomic. If the users.json update fails after
	// max retries, the group object is orphaned (exists in S3 but no user has it
	// in their GroupIDs). This is safe to ignore in practice: withRetry retries
	// once on concurrent-write conflicts, and users.json contention is very low.
	data, err := json.Marshal(group)
	if err != nil {
		return "", err
	}
	if err := gs.store.WriteObject(ctx, groupKey(groupID), data, ""); err != nil {
		return "", fmt.Errorf("create group: %w", err)
	}

	// Add groupID to all members in users.json
	if err := withRetry(ctx, gs.store, usersKey, gs.logger, func(raw []byte) ([]byte, error) {
		if raw == nil {
			return nil, errUsersMissing
		}
		ud, err := decodeUsers(raw)
		if err != nil {
			return nil, err
		}
		for i := range ud.Users {
			if slices.Contains(allMembers, ud.Users[i].ID) {
				ud.Users[i].GroupIDs = append(ud.Users[i].GroupIDs, groupID)
			}
		}
		return json.Marshal(ud)
	}); err != nil {
		return "", fmt.Errorf("update users: %w", err)
	}

	return groupID, nil
}

// listGroupsConcurrency limits how many groups a list operation reads at once.
const listGroupsConcurrency = 8

// collectGroups calls build for each group ID, some at the same time. It returns
// the results in the order of groupIDs and omits each group for which build
// returns false. The result is never nil.
func collectGroups[T any](groupIDs []string, build func(id string) (T, bool)) []T {
	// Each goroutine writes only its own slot, so the order of groupIDs is kept.
	// A nil slot marks a group that was skipped.
	found := make([]*T, len(groupIDs))
	var eg errgroup.Group
	eg.SetLimit(listGroupsConcurrency)
	for i, id := range groupIDs {
		eg.Go(func() error {
			if v, ok := build(id); ok {
				found[i] = &v
			}
			return nil
		})
	}
	_ = eg.Wait() // The goroutines never return an error.

	results := make([]T, 0, len(groupIDs))
	for _, v := range found {
		if v != nil {
			results = append(results, *v)
		}
	}
	return results
}

// readListedGroup reads one group of a list. It logs a warning and returns false
// when it cannot read the group.
func (gs *GroupService) readListedGroup(ctx context.Context, groupID string) (domain.Group, bool) {
	g, err := readGroup(ctx, gs.store, groupID)
	if err != nil {
		gs.logger.Warn("cannot read group, skipping", zap.String("group_id", groupID), zap.Error(err))
		return domain.Group{}, false
	}
	return g, true
}

func (gs *GroupService) ListGroups(ctx context.Context, userID string) ([]GroupSummary, error) {
	ud, err := readUsers(ctx, gs.store)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var groupIDs []string
	if i := findUser(ud, userID); i >= 0 {
		groupIDs = ud.Users[i].GroupIDs
	}

	return collectGroups(groupIDs, func(id string) (GroupSummary, bool) {
		g, ok := gs.readListedGroup(ctx, id)
		if !ok {
			return GroupSummary{}, false
		}
		balances, err := domain.ComputeBalances(g)
		if err != nil {
			gs.logger.Warn("cannot compute balances, skipping", zap.String("group_id", id), zap.Error(err))
			return GroupSummary{}, false
		}
		return GroupSummary{
			ID:         id,
			Name:       g.Name,
			Currency:   g.Currency,
			NetBalance: balances[userID],
		}, true
	}), nil
}

// ListAllGroups returns each group that one user or more belongs to, sorted by
// name without case and then by ID. The result is never nil when err is nil.
func (gs *GroupService) ListAllGroups(ctx context.Context) ([]AdminGroupSummary, error) {
	ud, err := readUsers(ctx, gs.store)
	if errors.Is(err, store.ErrNotFound) {
		return []AdminGroupSummary{}, nil
	}
	if err != nil {
		return nil, err
	}

	members := make(map[string][]domain.Member)
	for _, u := range ud.Users {
		for _, id := range u.GroupIDs {
			members[id] = append(members[id], domain.Member{ID: u.ID, Username: u.Username})
		}
	}

	summaries := collectGroups(slices.Collect(maps.Keys(members)), func(id string) (AdminGroupSummary, bool) {
		g, ok := gs.readListedGroup(ctx, id)
		if !ok {
			return AdminGroupSummary{}, false
		}
		slices.SortFunc(members[id], func(a, b domain.Member) int {
			return strings.Compare(a.Username, b.Username)
		})
		return AdminGroupSummary{ID: id, Name: g.Name, Currency: g.Currency, Members: members[id]}, true
	})
	slices.SortFunc(summaries, func(a, b AdminGroupSummary) int {
		return cmp.Or(
			strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			strings.Compare(a.ID, b.ID),
		)
	})
	return summaries, nil
}

func (gs *GroupService) GetGroup(ctx context.Context, groupID string) (*GroupDetail, error) {
	var (
		g                  domain.Group
		ud                 domain.UsersData
		groupErr, usersErr error
		wg                 sync.WaitGroup
	)
	wg.Go(func() { g, groupErr = readGroup(ctx, gs.store, groupID) })
	wg.Go(func() { ud, usersErr = readUsers(ctx, gs.store) })
	wg.Wait()
	// The group error comes first, so a missing group is reported as such.
	if groupErr != nil {
		return nil, groupErr
	}
	if usersErr != nil {
		return nil, usersErr
	}
	balances, err := domain.ComputeBalances(g)
	if err != nil {
		return nil, err
	}
	return &GroupDetail{
		ID:          groupID,
		Name:        g.Name,
		Members:     resolveMembers(ud, g.Members),
		Currency:    g.Currency,
		Balances:    balances,
		Settlements: domain.ComputeSettlements(balances),
	}, nil
}

func (gs *GroupService) LeaveGroup(ctx context.Context, groupID, userID string) error {
	// Check balance is zero
	g, err := readGroup(ctx, gs.store, groupID)
	if err != nil {
		return err
	}
	balances, err := domain.ComputeBalances(g)
	if err != nil {
		return err
	}
	if b := balances[userID]; b.Amount != 0 {
		return fmt.Errorf("cannot leave: outstanding balance of %s", b)
	}

	// Remove groupID from user's record
	return withRetry(ctx, gs.store, usersKey, gs.logger, func(raw []byte) ([]byte, error) {
		if raw == nil {
			return nil, errUsersMissing
		}
		ud, err := decodeUsers(raw)
		if err != nil {
			return nil, err
		}
		for i := range ud.Users {
			if ud.Users[i].ID == userID {
				ud.Users[i].GroupIDs = removeString(ud.Users[i].GroupIDs, groupID)
				if ud.Users[i].FavouriteGroupID == groupID {
					ud.Users[i].FavouriteGroupID = ""
				}
			}
		}
		return json.Marshal(ud)
	})
}

func (gs *GroupService) DeleteGroup(ctx context.Context, groupID string) error {
	g, err := readGroup(ctx, gs.store, groupID)
	if err != nil {
		return err
	}
	balances, err := domain.ComputeBalances(g)
	if err != nil {
		return err
	}
	for _, b := range balances {
		if b.Amount != 0 {
			return ErrOutstandingBalances
		}
	}

	// Soft delete: remove the group ID from all members in users.json but leave
	// the group object in S3. This preserves the transaction history if needed.
	return withRetry(ctx, gs.store, usersKey, gs.logger, func(raw []byte) ([]byte, error) {
		if raw == nil {
			return nil, errUsersMissing
		}
		ud, err := decodeUsers(raw)
		if err != nil {
			return nil, err
		}
		for i := range ud.Users {
			ud.Users[i].GroupIDs = removeString(ud.Users[i].GroupIDs, groupID)
			if ud.Users[i].FavouriteGroupID == groupID {
				ud.Users[i].FavouriteGroupID = ""
			}
		}
		return json.Marshal(ud)
	})
}

// ReadGroup returns the stored group with that ID.
func (gs *GroupService) ReadGroup(ctx context.Context, groupID string) (domain.Group, error) {
	return readGroup(ctx, gs.store, groupID)
}

// resolveMembers pairs each member ID with its username, keeping the order of
// ids. An ID with no user record is used as its own username.
func resolveMembers(ud domain.UsersData, ids []string) []domain.Member {
	usernames := make(map[string]string, len(ud.Users))
	for _, u := range ud.Users {
		usernames[u.ID] = u.Username
	}
	members := make([]domain.Member, len(ids))
	for i, id := range ids {
		username, ok := usernames[id]
		if !ok {
			username = id
		}
		members[i] = domain.Member{ID: id, Username: username}
	}
	return members
}

func (gs *GroupService) validateMembersExist(ctx context.Context, members []string) error {
	ud, err := readUsers(ctx, gs.store)
	if errors.Is(err, store.ErrNotFound) {
		return ErrUnknownMembers
	}
	if err != nil {
		return err
	}
	known := make(map[string]struct{}, len(ud.Users))
	for _, u := range ud.Users {
		known[u.ID] = struct{}{}
	}
	var missing []string
	for _, m := range members {
		if _, ok := known[m]; !ok {
			missing = append(missing, m)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: %v", ErrUnknownMembers, missing)
	}
	return nil
}

func validateNoDuplicates(members []string) error {
	seen := make(map[string]struct{}, len(members))
	for _, m := range members {
		if _, ok := seen[m]; ok {
			return fmt.Errorf("%w: %s", ErrDuplicateMembers, m)
		}
		seen[m] = struct{}{}
	}
	return nil
}
