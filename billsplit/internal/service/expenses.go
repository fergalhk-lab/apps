// billsplit/internal/service/expenses.go
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

var ErrEventNotFound = errors.New("event not found")

// ErrNotExpenseCreator is returned when a user tries to cancel an expense that
// someone else added.
var ErrNotExpenseCreator = errors.New("only the user who added this expense can cancel it")

// ErrDuplicateExpense is returned when an expense matches one added recently.
var ErrDuplicateExpense = errors.New("an identical expense was added recently; if this is a different expense, change the description")

type ExpenseService struct {
	store         store.Store
	dedupLookback time.Duration
	logger        *zap.Logger
}

// NewExpenseService returns an ExpenseService that rejects an expense identical
// to one added within dedupLookback. A lookback of zero or less disables the check.
func NewExpenseService(s store.Store, dedupLookback time.Duration, logger *zap.Logger) *ExpenseService {
	return &ExpenseService{store: s, dedupLookback: dedupLookback, logger: logger.Named("service.expenses")}
}

// AddExpense appends a new expense event to the group. originalExpense is
// non-nil only when the input currency differs from the group's base currency.
func (es *ExpenseService) AddExpense(ctx context.Context, groupID, createdBy, description, paidBy string, amount money.Money, splits map[string]money.Money, originalExpense *money.Money) (string, error) {
	eventID := uuid.New().String()
	return eventID, withRetry(ctx, es.store, groupKey(groupID), es.logger, func(data []byte) ([]byte, error) {
		if data == nil {
			return nil, store.ErrNotFound
		}
		var g domain.Group
		if err := json.Unmarshal(data, &g); err != nil {
			return nil, err
		}
		memberSet := make(map[string]struct{}, len(g.Members))
		for _, m := range g.Members {
			memberSet[m] = struct{}{}
		}
		if _, ok := memberSet[createdBy]; !ok {
			return nil, fmt.Errorf("user is not a member of this group")
		}
		if _, ok := memberSet[paidBy]; !ok {
			return nil, fmt.Errorf("paidBy must be a group member")
		}
		if amount.Currency != g.Currency {
			return nil, fmt.Errorf("amount currency %s does not match group currency %s", amount.Currency, g.Currency)
		}
		if err := domain.ValidateSplits(amount, splits, g.Members); err != nil {
			return nil, err
		}
		now := time.Now().UTC()
		// Checked here so that a retry after a write conflict sees the
		// concurrent write that caused it.
		if es.dedupLookback > 0 && hasDuplicate(g.Events, now.Add(-es.dedupLookback), description, enteredAmount(amount, originalExpense)) {
			return nil, ErrDuplicateExpense
		}
		g.Events = append(g.Events, domain.Event{
			ID:              eventID,
			Type:            domain.EventTypeExpense,
			CreatedAt:       now,
			CreatedBy:       createdBy,
			Description:     description,
			Amount:          amount,
			PaidBy:          paidBy,
			Splits:          splits,
			OriginalExpense: originalExpense,
		})
		return json.Marshal(g)
	})
}

// enteredAmount is the amount as the user typed it: the pre-conversion amount
// when there is one, so that exchange rate movement doesn't hide a duplicate.
func enteredAmount(amount money.Money, originalExpense *money.Money) money.Money {
	if originalExpense != nil {
		return *originalExpense
	}
	return amount
}

// hasDuplicate reports whether events holds an uncancelled expense created after
// since with the same description and entered amount.
func hasDuplicate(events []domain.Event, since time.Time, description string, entered money.Money) bool {
	return slices.ContainsFunc(omitReversed(events), func(e domain.Event) bool {
		return e.Type == domain.EventTypeExpense &&
			e.CreatedAt.After(since) &&
			e.Description == description &&
			enteredAmount(e.Amount, e.OriginalExpense) == entered
	})
}

func (es *ExpenseService) CancelExpense(ctx context.Context, groupID, cancelledBy, eventID string) error {
	reversalID := uuid.New().String()
	return withRetry(ctx, es.store, groupKey(groupID), es.logger, func(data []byte) ([]byte, error) {
		if data == nil {
			return nil, store.ErrNotFound
		}
		var g domain.Group
		if err := json.Unmarshal(data, &g); err != nil {
			return nil, err
		}
		i := slices.IndexFunc(g.Events, func(e domain.Event) bool {
			return e.ID == eventID && e.Type == domain.EventTypeExpense
		})
		if i < 0 {
			return nil, ErrEventNotFound
		}
		if g.Events[i].CreatedBy != cancelledBy {
			return nil, ErrNotExpenseCreator
		}
		if slices.ContainsFunc(g.Events, func(e domain.Event) bool {
			return e.Type == domain.EventTypeReversal && e.ReversedEventID == eventID
		}) {
			return nil, fmt.Errorf("expense already cancelled")
		}
		g.Events = append(g.Events, domain.Event{
			ID:              reversalID,
			Type:            domain.EventTypeReversal,
			CreatedAt:       time.Now().UTC(),
			CreatedBy:       cancelledBy,
			ReversedEventID: eventID,
		})
		return json.Marshal(g)
	})
}

// omitReversed drops reversal events along with the expenses they cancelled,
// leaving every other event untouched.
func omitReversed(events []domain.Event) []domain.Event {
	cancelled := make(map[string]struct{})
	for _, e := range events {
		if e.Type == domain.EventTypeReversal {
			cancelled[e.ReversedEventID] = struct{}{}
		}
	}
	if len(cancelled) == 0 {
		return events
	}
	kept := make([]domain.Event, 0, len(events))
	for _, e := range events {
		if e.Type == domain.EventTypeReversal {
			continue
		}
		if _, ok := cancelled[e.ID]; ok {
			continue
		}
		kept = append(kept, e)
	}
	return kept
}

// ListEvents returns events newest-first with pagination. Returns the slice for
// the requested page and the total count. Unless includeReversed is set,
// reversal events and the expenses they cancelled are omitted. Filtering happens
// before pagination so that pages stay full and total matches what callers see.
// Balances are unaffected: domain.ComputeBalances still replays reversals.
func (es *ExpenseService) ListEvents(ctx context.Context, groupID string, limit, offset int, includeReversed bool) ([]domain.Event, int, error) {
	data, _, err := es.store.ReadObject(ctx, groupKey(groupID))
	if err != nil {
		return nil, 0, err
	}
	var g domain.Group
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, 0, err
	}

	events := g.Events
	if !includeReversed {
		events = omitReversed(events)
	}

	// reverse for newest-first
	reversed := make([]domain.Event, len(events))
	for i, e := range events {
		reversed[len(events)-1-i] = e
	}

	total := len(reversed)
	if offset >= total {
		return []domain.Event{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return reversed[offset:end], total, nil
}
