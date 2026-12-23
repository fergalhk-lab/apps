package money_test

import (
	"math"
	"testing"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExponent(t *testing.T) {
	assert.Equal(t, 0, money.Exponent("JPY"))
	assert.Equal(t, 3, money.Exponent("KWD"))
	assert.Equal(t, 2, money.Exponent("GBP"))
	assert.Equal(t, 2, money.Exponent("ZZZ"))
}

func TestValidate(t *testing.T) {
	require.NoError(t, money.New(1, "GBP").Validate())
	for _, c := range []string{"", "gbp", "GB", "GBPX", "G1P"} {
		require.Error(t, money.New(1, c).Validate(), c)
	}
	require.NoError(t, money.New(1<<53, "GBP").Validate())
	require.NoError(t, money.New(-(1<<53), "GBP").Validate())
	require.ErrorContains(t, money.New(1<<53+1, "GBP").Validate(), "amount out of range")
	require.ErrorContains(t, money.New(-(1<<53)-1, "GBP").Validate(), "amount out of range")
}

func TestAddSub(t *testing.T) {
	sum, err := money.New(150, "GBP").Add(money.New(275, "GBP"))
	require.NoError(t, err)
	assert.Equal(t, money.New(425, "GBP"), sum)
	diff, err := money.New(150, "GBP").Sub(money.New(275, "GBP"))
	require.NoError(t, err)
	assert.Equal(t, money.New(-125, "GBP"), diff)
	_, err = money.New(1, "GBP").Add(money.New(1, "EUR"))
	require.ErrorIs(t, err, money.ErrCurrencyMismatch)
	_, err = money.New(1, "GBP").Sub(money.New(1, "EUR"))
	require.ErrorIs(t, err, money.ErrCurrencyMismatch)
}

func TestFromFloat(t *testing.T) {
	cases := []struct {
		in   float64
		cur  string
		want int64
	}{
		{19.99, "GBP", 1999}, {0.1 + 0.2, "GBP", 30}, {0.125, "GBP", 13}, {-0.125, "GBP", -13},
		{1504.56, "JPY", 1505}, {3.0714, "KWD", 3071}, {0, "GBP", 0},
	}
	for _, c := range cases {
		got, err := money.FromFloat(c.in, c.cur)
		require.NoError(t, err)
		assert.Equal(t, money.New(c.want, c.cur), got)
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e30} {
		_, err := money.FromFloat(bad, "GBP")
		require.Error(t, err)
	}
}

func TestFloatAndString(t *testing.T) {
	assert.InDelta(t, 12.5, money.New(1250, "GBP").Float(), 1e-12)
	assert.InDelta(t, 1500, money.New(1500, "JPY").Float(), 1e-12)
	assert.Equal(t, "GBP 12.50", money.New(1250, "GBP").String())
	assert.Equal(t, "GBP -0.05", money.New(-5, "GBP").String())
	assert.Equal(t, "JPY -1500", money.New(-1500, "JPY").String())
	assert.Equal(t, "KWD 1.234", money.New(1234, "KWD").String())
}

func TestAllocate(t *testing.T) {
	amounts := func(ms []money.Money) []int64 {
		out := make([]int64, len(ms))
		for i, m := range ms {
			out[i] = m.Amount
		}
		return out
	}
	cases := []struct {
		total   int64
		weights []float64
		want    []int64
	}{
		{100, []float64{1, 1, 1}, []int64{34, 33, 33}},                     // tie goes to lowest index
		{10000, []float64{33.34, 33.33, 33.33}, []int64{3334, 3333, 3333}}, // exact input stays exact
		{9001, []float64{5001, 5000}, []int64{4501, 4500}},
		{5, []float64{0.025, 0.025}, []int64{3, 2}},
		{0, []float64{1, 1}, []int64{0, 0}},
		{100, []float64{1, 0}, []int64{100, 0}},
		{2, []float64{4, 1, 1}, []int64{2, 0, 0}}, // equal fractions with different integer parts tie
	}
	for _, c := range cases {
		got, err := money.Allocate(money.New(c.total, "GBP"), c.weights)
		require.NoError(t, err)
		assert.Equal(t, c.want, amounts(got))
		for _, m := range got {
			assert.Equal(t, "GBP", m.Currency)
		}
	}
}

func TestAllocate_Errors(t *testing.T) {
	for _, w := range [][]float64{nil, {0, 0}, {1, -1}, {math.NaN(), 1}} {
		_, err := money.Allocate(money.New(100, "GBP"), w)
		require.Error(t, err)
	}
	_, err := money.Allocate(money.New(-1, "GBP"), []float64{1})
	require.Error(t, err)
}
