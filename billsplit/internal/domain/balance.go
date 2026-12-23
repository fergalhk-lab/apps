// billsplit/internal/domain/balance.go
package domain

import (
	"fmt"
	"sort"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
)

// ComputeBalances replays the group event log and returns each member's
// net balance in the group currency. Positive = owed money; negative = owes
// money. It fails if an event holds an amount in another currency.
func ComputeBalances(g Group) (map[string]money.Money, error) {
	balances := make(map[string]money.Money, len(g.Members))
	for _, m := range g.Members {
		balances[m] = money.New(0, g.Currency)
	}

	// update applies op to the user's balance, starting from zero for a name
	// that is not in the member list.
	update := func(user string, op func(money.Money, money.Money) (money.Money, error), amount money.Money) error {
		balance, ok := balances[user]
		if !ok {
			balance = money.New(0, g.Currency)
		}
		result, err := op(balance, amount)
		if err != nil {
			return fmt.Errorf("balance of %q: %w", user, err)
		}
		balances[user] = result
		return nil
	}

	// applyExpense credits the payer and debits each split using credit and
	// debit; swapping the two reverses the expense.
	applyExpense := func(e Event, credit, debit func(money.Money, money.Money) (money.Money, error)) error {
		if err := update(e.PaidBy, credit, e.Amount); err != nil {
			return err
		}
		for user, split := range e.Splits {
			if err := update(user, debit, split); err != nil {
				return err
			}
		}
		return nil
	}

	// index expenses for fast reversal lookup
	expenses := make(map[string]Event, len(g.Events))
	for _, e := range g.Events {
		if e.Type == EventTypeExpense {
			expenses[e.ID] = e
		}
	}

	for _, e := range g.Events {
		var err error
		switch e.Type {
		case EventTypeExpense:
			err = applyExpense(e, money.Money.Add, money.Money.Sub)
		case EventTypeReversal:
			if orig, ok := expenses[e.ReversedEventID]; ok {
				err = applyExpense(orig, money.Money.Sub, money.Money.Add)
			}
		case EventTypeSettlement:
			// from paid to, so from's balance improves and to's decreases
			if err = update(e.From, money.Money.Add, e.Amount); err == nil {
				err = update(e.To, money.Money.Sub, e.Amount)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("event %s: %w", e.ID, err)
		}
	}

	return balances, nil
}

// ComputeSettlements returns the minimal list of payments that would settle
// all balances, which must share a currency. Debtors are matched greedily
// against creditors in alphabetical order, which ensures deterministic output.
func ComputeSettlements(balances map[string]money.Money) []Settlement {
	type entry struct {
		user     string
		amount   int64 // absolute value in minor units
		currency string
	}

	var debtors, creditors []entry
	for user, bal := range balances {
		if bal.Amount < 0 {
			debtors = append(debtors, entry{user, -bal.Amount, bal.Currency})
		} else if bal.Amount > 0 {
			creditors = append(creditors, entry{user, bal.Amount, bal.Currency})
		}
	}

	sort.Slice(debtors, func(i, j int) bool { return debtors[i].user < debtors[j].user })
	sort.Slice(creditors, func(i, j int) bool { return creditors[i].user < creditors[j].user })

	result := make([]Settlement, 0)
	i, j := 0, 0
	for i < len(debtors) && j < len(creditors) {
		amount := min(debtors[i].amount, creditors[j].amount)
		debtors[i].amount -= amount
		creditors[j].amount -= amount
		result = append(result, Settlement{
			From:   debtors[i].user,
			To:     creditors[j].user,
			Amount: money.New(amount, debtors[i].currency),
		})
		if debtors[i].amount == 0 {
			i++
		}
		if creditors[j].amount == 0 {
			j++
		}
	}

	return result
}
