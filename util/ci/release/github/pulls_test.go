package github

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recorded struct {
	Method string
	Path   string
	Query  map[string][]string
	Body   string
	Auth   string
}

func newServer(t *testing.T, status int, response string) (*Client, *[]recorded) {
	t.Helper()
	var reqs []recorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		reqs = append(reqs, recorded{r.Method, r.URL.Path, r.URL.Query(), string(b), r.Header.Get("Authorization")})
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, Token: "tok"}, &reqs
}

func TestFindOpen_Found(t *testing.T) {
	c, reqs := newServer(t, 200, `[{"number": 7, "body": "b"}]`)
	pr, err := c.FindOpen(context.Background(), "org", "repo", "release/app")
	require.NoError(t, err)
	assert.Equal(t, &PR{Number: 7, Body: "b"}, pr)
	require.Len(t, *reqs, 1)
	r := (*reqs)[0]
	assert.Equal(t, "GET", r.Method)
	assert.Equal(t, "/repos/org/repo/pulls", r.Path)
	assert.Equal(t, []string{"org:release/app"}, r.Query["head"])
	assert.Equal(t, []string{"open"}, r.Query["state"])
}

func TestFindOpen_None(t *testing.T) {
	c, _ := newServer(t, 200, `[]`)
	pr, err := c.FindOpen(context.Background(), "org", "repo", "release/app")
	require.NoError(t, err)
	assert.Nil(t, pr)
}

func TestCreate(t *testing.T) {
	c, reqs := newServer(t, 201, `{}`)
	require.NoError(t, c.Create(context.Background(), "org", "repo", "Release app", "release/app", "main", "x"))
	require.Len(t, *reqs, 1)
	r := (*reqs)[0]
	assert.Equal(t, "POST", r.Method)
	assert.Equal(t, "/repos/org/repo/pulls", r.Path)
	assert.JSONEq(t, `{"title":"Release app","head":"release/app","base":"main","body":"x"}`, r.Body)
}

func TestUpdateBody(t *testing.T) {
	c, reqs := newServer(t, 200, `{}`)
	require.NoError(t, c.UpdateBody(context.Background(), "org", "repo", 7, "y"))
	require.Len(t, *reqs, 1)
	r := (*reqs)[0]
	assert.Equal(t, "PATCH", r.Method)
	assert.Equal(t, "/repos/org/repo/pulls/7", r.Path)
	assert.JSONEq(t, `{"body":"y"}`, r.Body)
}

func TestClose(t *testing.T) {
	c, reqs := newServer(t, 200, `{}`)
	require.NoError(t, c.Close(context.Background(), "org", "repo", 7, "superseded"))
	require.Len(t, *reqs, 2)
	assert.Equal(t, "POST", (*reqs)[0].Method)
	assert.Equal(t, "/repos/org/repo/issues/7/comments", (*reqs)[0].Path)
	assert.JSONEq(t, `{"body":"superseded"}`, (*reqs)[0].Body)
	assert.Equal(t, "PATCH", (*reqs)[1].Method)
	assert.Equal(t, "/repos/org/repo/pulls/7", (*reqs)[1].Path)
	assert.JSONEq(t, `{"state":"closed"}`, (*reqs)[1].Body)
}

func TestErrorStatus(t *testing.T) {
	c, _ := newServer(t, 422, `{"message":"Validation Failed"}`)
	err := c.Create(context.Background(), "org", "repo", "t", "b", "main", "x")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "422")
	assert.Contains(t, err.Error(), "POST")
	assert.Contains(t, err.Error(), "/repos/org/repo/pulls")
	assert.Contains(t, err.Error(), "Validation Failed")
	assert.NotContains(t, err.Error(), "tok")
}

func TestErrorBodyTruncated(t *testing.T) {
	long := make([]byte, 5000)
	for i := range long {
		long[i] = 'a'
	}
	c, _ := newServer(t, 500, string(long))
	err := c.UpdateBody(context.Background(), "org", "repo", 1, "x")
	require.Error(t, err)
	assert.Less(t, len(err.Error()), 800)
}

func TestAuthHeader(t *testing.T) {
	c, reqs := newServer(t, 200, `[]`)
	_, err := c.FindOpen(context.Background(), "org", "repo", "b")
	require.NoError(t, err)
	assert.Equal(t, "Bearer tok", (*reqs)[0].Auth)
}
