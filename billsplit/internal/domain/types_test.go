package domain

import (
	"encoding/json"
	"testing"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEventJSON_ZeroAmountKeepsCurrency(t *testing.T) {
	data, err := json.Marshal(Event{Type: EventTypeExpense, Amount: money.New(0, "GBP")})
	require.NoError(t, err)

	var got Event
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, money.New(0, "GBP"), got.Amount)
}

func TestEventJSON_ReversalHasNoAmount(t *testing.T) {
	data, err := json.Marshal(Event{Type: EventTypeReversal, ReversedEventID: "e1"})
	require.NoError(t, err)

	assert.NotContains(t, string(data), `"amount"`)
}
