package e2e

import (
	"context"
	"fmt"
	"net/http"
)

const (
	fxAmount   = 10.0
	fxCurrency = "USD"
)

// fxExpense adds an expense in USD to the EUR group and checks that the
// newest event keeps the original currency and amount.
func (s *scenario) fxExpense(ctx context.Context) error {
	u1, u2 := s.cfg.User1.Username, s.cfg.User2.Username
	if _, err := s.u2.expectJSON(ctx, http.MethodPost, "/api/groups/"+s.groupID+"/expenses",
		expenseBody{Description: "e2e hotel", Amount: fxAmount, Currency: fxCurrency, PaidBy: u2, Splits: map[string]float64{u1: 5, u2: 5}},
		http.StatusCreated, &createdID{}); err != nil {
		return err
	}
	page, r, err := s.u2.listEvents(ctx, s.groupID, "")
	if err != nil {
		return err
	}
	if len(page.Events) == 0 {
		return r.errorf("no events")
	}
	ev := page.Events[0]
	if ev.Description != "e2e hotel" {
		return r.mismatch("newest event", "e2e hotel", ev.Description)
	}
	if ev.OriginalExpense == nil || ev.OriginalExpense.Currency != fxCurrency || ev.OriginalExpense.Amount != fxAmount {
		return r.mismatch("originalExpense", fmt.Sprintf("{%s %v}", fxCurrency, fxAmount), fmt.Sprintf("%+v", ev.OriginalExpense))
	}
	if ev.Amount <= 0 {
		return r.mismatch("amount", "above 0", ev.Amount)
	}
	s.fxEvent = ev
	return nil
}

// fxConversion compares the converted amount with our own calculation from
// the provider rates. Without provider rates the step is SKIP.
func (s *scenario) fxConversion(ctx context.Context) error {
	if s.providerRates == nil {
		return skipf("no provider rates: %v", s.providerErr)
	}
	want, err := expectedConversion(fxAmount, fxCurrency, "EUR", s.providerRates)
	if err != nil {
		return err
	}
	if !withinTolerance(s.fxEvent.Amount, want, conversionTolerance) {
		return fmt.Errorf("converted amount: want %v within %v%%, got %v", want, conversionTolerance*100, s.fxEvent.Amount)
	}
	return nil
}
