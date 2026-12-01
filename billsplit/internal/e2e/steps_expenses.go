package e2e

import (
	"context"
	"fmt"
	"net/http"
)

type expenseBody struct {
	Description string             `json:"description"`
	Amount      float64            `json:"amount"`
	Currency    string             `json:"currency,omitempty"`
	PaidBy      string             `json:"paidBy"`
	Splits      map[string]float64 `json:"splits"`
}

// event is one entry of GET /api/groups/{id}/expenses.
type event struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	Description     string `json:"description"`
	OriginalExpense *struct {
		Currency string  `json:"currency"`
		Amount   float64 `json:"amount"`
	} `json:"originalExpense"`
	Amount float64 `json:"amount"`
}

// eventsPage is the body of GET /api/groups/{id}/expenses.
type eventsPage struct {
	Events []event `json:"events"`
	Total  int     `json:"total"`
}

func (c *client) listEvents(ctx context.Context, groupID, query string) (eventsPage, *response, error) {
	var p eventsPage
	r, err := c.expectJSON(ctx, http.MethodGet, "/api/groups/"+groupID+"/expenses"+query, nil, http.StatusOK, &p)
	return p, r, err
}

// expense adds an expense in the group currency and checks balances,
// suggested settlements and net balances.
func (s *scenario) expense(ctx context.Context) error {
	u1, u2 := s.cfg.User1.Username, s.cfg.User2.Username
	base := "/api/groups/" + s.groupID
	if _, err := s.u1.expectJSON(ctx, http.MethodPost, base+"/expenses",
		expenseBody{Description: "e2e dinner", Amount: 30, PaidBy: u1, Splits: map[string]float64{u1: 10, u2: 20}},
		http.StatusCreated, &createdID{}); err != nil {
		return err
	}
	if err := s.requireDinnerState(ctx); err != nil {
		return err
	}
	_, err := s.u1.expectStatus(ctx, http.MethodPost, base+"/expenses",
		expenseBody{Description: "e2e bad split", Amount: 30, PaidBy: u1, Splits: map[string]float64{u1: 10, u2: 10}},
		http.StatusBadRequest)
	return err
}

// requireDinnerState requires the balances, suggested settlement and net
// balances that the "e2e dinner" expense alone gives.
func (s *scenario) requireDinnerState(ctx context.Context) error {
	u1, u2 := s.cfg.User1.Username, s.cfg.User2.Username
	var d groupDetail
	r, err := s.u1.expectJSON(ctx, http.MethodGet, "/api/groups/"+s.groupID, nil, http.StatusOK, &d)
	if err != nil {
		return err
	}
	if err := requireBalances(r, d.Balances, map[string]float64{u1: 20, u2: -20}); err != nil {
		return err
	}
	if len(d.Settlements) != 1 {
		return r.mismatch("settlements", "1 entry", fmt.Sprintf("%+v", d.Settlements))
	}
	if st := d.Settlements[0]; st.From != u2 || st.To != u1 || !near(st.Amount, 20) {
		return r.mismatch("settlement", fmt.Sprintf("{%s %s 20}", u2, u1), fmt.Sprintf("%+v", st))
	}
	for c, want := range map[*client]float64{s.u1: 20, s.u2: -20} {
		list, err := c.listGroups(ctx)
		if err != nil {
			return err
		}
		found := false
		for _, g := range list {
			if g.ID == s.groupID {
				found = true
				if !near(g.NetBalance, want) {
					return fmt.Errorf("netBalance in GET /api/groups: want %v, got %v", want, g.NetBalance)
				}
			}
		}
		if !found {
			return fmt.Errorf("group %s is not in GET /api/groups", s.groupID)
		}
	}
	return nil
}

// cancel adds an expense, cancels it and checks the effects and the event list.
func (s *scenario) cancel(ctx context.Context) error {
	u1, u2 := s.cfg.User1.Username, s.cfg.User2.Username
	base := "/api/groups/" + s.groupID
	var taxi createdID
	if _, err := s.u2.expectJSON(ctx, http.MethodPost, base+"/expenses",
		expenseBody{Description: "e2e taxi", Amount: 8, PaidBy: u2, Splits: map[string]float64{u1: 4, u2: 4}},
		http.StatusCreated, &taxi); err != nil {
		return err
	}
	if taxi.ID == "" {
		return fmt.Errorf("POST %s/expenses: no id in response", base)
	}
	if _, err := s.u1.expectStatus(ctx, http.MethodDelete, base+"/expenses/"+taxi.ID, nil, http.StatusNoContent); err != nil {
		return err
	}
	if err := s.requireDinnerState(ctx); err != nil {
		return fmt.Errorf("after cancel: %w", err)
	}
	if _, err := s.u1.expectStatus(ctx, http.MethodDelete, base+"/expenses/"+taxi.ID, nil, http.StatusBadRequest); err != nil {
		return fmt.Errorf("second cancel: %w", err)
	}
	unknown, err := randomUUID()
	if err != nil {
		return err
	}
	if _, err := s.u1.expectStatus(ctx, http.MethodDelete, base+"/expenses/"+unknown, nil, http.StatusNotFound); err != nil {
		return err
	}

	page, r, err := s.u1.listEvents(ctx, s.groupID, "")
	if err != nil {
		return err
	}
	if page.Total != 1 || len(page.Events) != 1 || page.Events[0].Description != "e2e dinner" {
		return r.mismatch("default list", "total 1, one event e2e dinner", fmt.Sprintf("%+v", page))
	}

	page, r, err = s.u1.listEvents(ctx, s.groupID, "?reversed=true")
	if err != nil {
		return err
	}
	if page.Total != 3 || len(page.Events) != 3 {
		return r.mismatch("reversed list", "total 3, 3 events", fmt.Sprintf("%+v", page))
	}
	for i, want := range []string{"reversal", "expense", "expense"} {
		if page.Events[i].Type != want {
			return r.mismatch(fmt.Sprintf("type of event %d", i), want, page.Events[i].Type)
		}
	}

	page, r, err = s.u1.listEvents(ctx, s.groupID, "?reversed=true&limit=1&offset=1")
	if err != nil {
		return err
	}
	if page.Total != 3 || len(page.Events) != 1 || page.Events[0].Description != "e2e taxi" {
		return r.mismatch("page", "total 3, one event e2e taxi", fmt.Sprintf("%+v", page))
	}
	return nil
}
