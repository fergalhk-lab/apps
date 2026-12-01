// Package e2e holds an end-to-end scenario that exercises BillSplit over HTTP.
package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"
)

// DefaultProviderURL is the exchange rate provider the app is expected to use.
const DefaultProviderURL = "https://open.er-api.com/v6/latest/USD"

// conversionTolerance is the relative difference allowed between the app's
// converted amount and our own calculation, since rates move between fetches.
const conversionTolerance = 0.02

// expectedConversion converts amount from one currency to another using rates.
func expectedConversion(amount float64, from, to string, rates map[string]float64) (float64, error) {
	fromRate, ok := rates[from]
	if !ok {
		return 0, fmt.Errorf("no rate for currency %q", from)
	}
	toRate, ok := rates[to]
	if !ok {
		return 0, fmt.Errorf("no rate for currency %q", to)
	}
	if fromRate == 0 {
		return 0, fmt.Errorf("rate for currency %q is zero", from)
	}
	return amount / fromRate * toRate, nil
}

// withinTolerance reports whether |got-want| <= tol*|want|.
func withinTolerance(got, want, tol float64) bool {
	return math.Abs(got-want) <= tol*math.Abs(want)
}

// fetchProviderRates GETs rates from url, retrying up to attempts times with
// delay between attempts.
func fetchProviderRates(ctx context.Context, hc *http.Client, url string, attempts int, delay time.Duration) (map[string]float64, error) {
	var lastErr error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("fetch rates: %w (last error: %v)", ctx.Err(), lastErr)
			case <-time.After(delay):
			}
		}
		rates, err := fetchProviderRatesOnce(ctx, hc, url)
		if err == nil {
			return rates, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, fmt.Errorf("fetch rates after %d attempts: %w", attempts, lastErr)
}

func fetchProviderRatesOnce(ctx context.Context, hc *http.Client, url string) (map[string]float64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	var body struct {
		Result string             `json:"result"`
		Rates  map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if body.Result != "success" {
		return nil, fmt.Errorf("provider result %q", body.Result)
	}
	if len(body.Rates) == 0 {
		return nil, errors.New("provider returned no rates")
	}
	return body.Rates, nil
}
