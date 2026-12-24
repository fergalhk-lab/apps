package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLastSuccessfulSHA_PicksNewestPushOrDispatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/repos/fergalhk-lab/apps/actions/workflows/ci.yml/runs", r.URL.Path)
		assert.Equal(t, "main", r.URL.Query().Get("branch"))
		assert.Equal(t, "success", r.URL.Query().Get("status"))
		assert.Equal(t, "Bearer tok", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"workflow_runs":[
			{"event":"pull_request","head_sha":"p"},
			{"event":"workflow_dispatch","head_sha":"d"},
			{"event":"push","head_sha":"q"}]}`))
	}))
	defer srv.Close()

	sha, err := (&Client{BaseURL: srv.URL, Token: "tok"}).LastSuccessfulSHA(context.Background(), "fergalhk-lab/apps", "ci.yml", "main")
	require.NoError(t, err)
	assert.Equal(t, "d", sha)
}

func TestLastSuccessfulSHA_None(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"workflow_runs":[]}`))
	}))
	defer srv.Close()

	sha, err := (&Client{BaseURL: srv.URL, Token: "tok"}).LastSuccessfulSHA(context.Background(), "fergalhk-lab/apps", "ci.yml", "main")
	require.NoError(t, err)
	assert.Equal(t, "", sha)
}

func TestLastSuccessfulSHA_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := (&Client{BaseURL: srv.URL, Token: "tok"}).LastSuccessfulSHA(context.Background(), "fergalhk-lab/apps", "ci.yml", "main")
	require.Error(t, err)
}
