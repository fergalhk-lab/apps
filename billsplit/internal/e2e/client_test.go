package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestURLJoin(t *testing.T) {
	assert.Equal(t, "http://h/api/groups", joinURL("http://h", "/api/groups"))
	assert.Equal(t, "http://h/api/groups", joinURL("http://h/", "/api/groups"))
}

func TestRunUnreachable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rep := Run(ctx, Config{
		BaseURL: "http://127.0.0.1:1",
		User1:   Credentials{"a", "a"},
		User2:   Credentials{"b", "b"},
	})
	require.True(t, rep.Failed())
	require.Len(t, rep.Steps, 1)
	assert.Equal(t, "availability", rep.Steps[0].Name)
	assert.Equal(t, StatusFail, rep.Steps[0].Status)
	assert.NotEmpty(t, rep.Steps[0].Detail)
}
