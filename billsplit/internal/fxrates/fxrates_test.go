package fxrates_test

import (
	"testing"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/fergalhk-lab/apps/billsplit/internal/fxrates"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testRates() *fxrates.Rates {
	return &fxrates.Rates{Base: "USD", Rates: map[string]float64{"USD": 1, "EUR": 0.9, "JPY": 150.456, "KWD": 0.3071}}
}

func TestConvert(t *testing.T) {
	tests := []struct {
		name string
		in   money.Money
		to   string
		want money.Money
	}{
		{name: "same currency", in: money.New(1000, "USD"), to: "USD", want: money.New(1000, "USD")},
		{name: "rounds to cents", in: money.New(10001, "USD"), to: "EUR", want: money.New(9001, "EUR")},
		{name: "zero-decimal target", in: money.New(1000, "USD"), to: "JPY", want: money.New(1505, "JPY")},
		{name: "three-decimal target", in: money.New(1000, "USD"), to: "KWD", want: money.New(3071, "KWD")},
		{name: "cross rate", in: money.New(9000, "EUR"), to: "JPY", want: money.New(15046, "JPY")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := testRates().Convert(tc.in, tc.to)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestConvert_Errors(t *testing.T) {
	rates := testRates()
	rates.Rates["ZZZ"] = 0

	tests := []struct {
		name, from, to, wantErr string
	}{
		{name: "unknown from", from: "XYZ", to: "EUR", wantErr: "XYZ"},
		{name: "unknown to", from: "EUR", to: "XYZ", wantErr: "XYZ"},
		{name: "zero from-rate", from: "ZZZ", to: "EUR", wantErr: "ZZZ"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := rates.Convert(money.New(100, tc.from), tc.to)
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}
