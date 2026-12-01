package e2e

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExpectedConversion(t *testing.T) {
	rates := map[string]float64{"USD": 1, "EUR": 0.8, "GBP": 0.5}
	got, err := expectedConversion(10, "USD", "EUR", rates)
	require.NoError(t, err)
	assert.InDelta(t, 8.0, got, 1e-12)
	got, err = expectedConversion(10, "GBP", "EUR", rates)
	require.NoError(t, err)
	assert.InDelta(t, 16.0, got, 1e-12)
	_, err = expectedConversion(10, "XXX", "EUR", rates)
	require.Error(t, err)
	_, err = expectedConversion(10, "USD", "XXX", rates)
	require.Error(t, err)
	_, err = expectedConversion(10, "ZERO", "EUR", map[string]float64{"ZERO": 0, "EUR": 1})
	require.Error(t, err)
}

func TestWithinTolerance(t *testing.T) {
	assert.True(t, withinTolerance(101.9, 100, 0.02))
	assert.True(t, withinTolerance(98.1, 100, 0.02))
	assert.False(t, withinTolerance(102.1, 100, 0.02))
	assert.False(t, withinTolerance(97.9, 100, 0.02))
}

func TestFetchProviderRatesRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) <= 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"result":"success","rates":{"USD":1,"EUR":0.8}}`))
	}))
	defer srv.Close()

	rates, err := fetchProviderRates(t.Context(), srv.Client(), srv.URL, 3, time.Millisecond)
	require.NoError(t, err)
	assert.Equal(t, 0.8, rates["EUR"])
	assert.EqualValues(t, 3, calls.Load())
}

func TestFetchProviderRatesGivesUp(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := fetchProviderRates(t.Context(), srv.Client(), srv.URL, 3, time.Millisecond)
	require.Error(t, err)
	assert.EqualValues(t, 3, calls.Load())
}

func TestFetchProviderRatesRejectsNonSuccess(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"result":"error"}`))
	}))
	defer srv.Close()

	_, err := fetchProviderRates(t.Context(), srv.Client(), srv.URL, 2, time.Millisecond)
	require.Error(t, err)
	assert.EqualValues(t, 2, calls.Load())
}
