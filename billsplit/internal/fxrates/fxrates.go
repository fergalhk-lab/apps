package fxrates

import (
	"fmt"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
)

// S3Key is the object key used to store and retrieve exchange rates in S3.
const S3Key = "fxrates/latest.json"

// Rates holds USD-based exchange rates fetched from the provider.
// All values in Rates are relative to USD (USD = 1.0).
type Rates struct {
	Base              string             `json:"base"`
	Rates             map[string]float64 `json:"rates"`
	ProviderUpdatedAt time.Time          `json:"providerUpdatedAt"`
	SyncedAt          time.Time          `json:"syncedAt"`
}

// Convert converts m to another currency using USD as the pivot, rounding to
// the minor unit of the target currency. Returns an error if either currency
// code is absent from the rates map.
func (r *Rates) Convert(m money.Money, to string) (money.Money, error) {
	if m.Currency == to {
		return m, nil
	}
	fromRate, ok := r.Rates[m.Currency]
	if !ok {
		return money.Money{}, fmt.Errorf("unknown currency: %s", m.Currency)
	}
	if fromRate == 0 {
		return money.Money{}, fmt.Errorf("invalid rate for currency %s: zero value", m.Currency)
	}
	toRate, ok := r.Rates[to]
	if !ok {
		return money.Money{}, fmt.Errorf("unknown currency: %s", to)
	}
	return money.FromFloat(m.Float()/fromRate*toRate, to)
}
