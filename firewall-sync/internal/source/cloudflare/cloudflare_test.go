package cloudflare

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func serve(t *testing.T, status int, body string) *Source {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/ips", r.URL.Path)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	s := New()
	s.BaseURL = srv.URL
	return s
}

func TestRanges_OK(t *testing.T) {
	s := serve(t, 200, `{"success": true, "result": {"ipv4_cidrs": ["173.245.48.0/20"], "ipv6_cidrs": ["2400:cb00::/32"]}}`)
	got, err := s.Ranges(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []netip.Prefix{
		netip.MustParsePrefix("173.245.48.0/20"),
		netip.MustParsePrefix("2400:cb00::/32"),
	}, got)
}

func TestRanges_StatusNot200(t *testing.T) {
	s := serve(t, 503, `{"success": true, "result": {"ipv4_cidrs": ["173.245.48.0/20"]}}`)
	_, err := s.Ranges(context.Background())
	require.Error(t, err)
}

func TestRanges_SuccessFalse(t *testing.T) {
	s := serve(t, 200, `{"success": false, "result": {"ipv4_cidrs": ["173.245.48.0/20"]}}`)
	_, err := s.Ranges(context.Background())
	require.Error(t, err)
}

func TestRanges_NotJSON(t *testing.T) {
	s := serve(t, 200, `<html>error</html>`)
	_, err := s.Ranges(context.Background())
	require.Error(t, err)
}

func TestRanges_EmptyIPv4(t *testing.T) {
	s := serve(t, 200, `{"success": true, "result": {"ipv4_cidrs": [], "ipv6_cidrs": ["2400:cb00::/32"]}}`)
	_, err := s.Ranges(context.Background())
	require.Error(t, err)
}

func TestRanges_BadRange(t *testing.T) {
	s := serve(t, 200, `{"success": true, "result": {"ipv4_cidrs": ["not-a-range"]}}`)
	_, err := s.Ranges(context.Background())
	require.Error(t, err)
}

func TestRanges_NoIPv6(t *testing.T) {
	s := serve(t, 200, `{"success": true, "result": {"ipv4_cidrs": ["173.245.48.0/20"]}}`)
	got, err := s.Ranges(context.Background())
	require.NoError(t, err)
	assert.Len(t, got, 1)
}
