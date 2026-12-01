// Package cloudflare reads the published Cloudflare IP ranges.
package cloudflare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"time"

	"github.com/fergalhk-lab/apps/firewall-sync/internal/firewall"
)

// maxBodyBytes caps how much of the response body is read.
const maxBodyBytes = 1 << 20

// DefaultBaseURL is the Cloudflare API base URL.
const DefaultBaseURL = "https://api.cloudflare.com/client/v4"

var _ firewall.Source = (*Source)(nil)

// Source fetches Cloudflare IP ranges from the public /ips endpoint.
type Source struct {
	BaseURL string
	Client  *http.Client
}

// New returns a Source using DefaultBaseURL and a 30 second timeout.
func New() *Source {
	return &Source{BaseURL: DefaultBaseURL, Client: &http.Client{Timeout: 30 * time.Second}}
}

type response struct {
	Success bool `json:"success"`
	Result  struct {
		IPv4 []string `json:"ipv4_cidrs"`
		IPv6 []string `json:"ipv6_cidrs"`
	} `json:"result"`
}

// Ranges returns the IPv4 ranges followed by the IPv6 ranges, each masked.
func (s *Source) Ranges(ctx context.Context) ([]netip.Prefix, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.BaseURL+"/ips", nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch cloudflare ranges: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch cloudflare ranges: unexpected status %d", resp.StatusCode)
	}
	var body response
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes)).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode cloudflare response: %w", err)
	}
	if !body.Success {
		return nil, errors.New("cloudflare response reported success=false")
	}
	if len(body.Result.IPv4) == 0 {
		return nil, errors.New("cloudflare response has no IPv4 ranges")
	}
	out := make([]netip.Prefix, 0, len(body.Result.IPv4)+len(body.Result.IPv6))
	for _, list := range [][]string{body.Result.IPv4, body.Result.IPv6} {
		for _, c := range list {
			p, err := netip.ParsePrefix(c)
			if err != nil {
				return nil, fmt.Errorf("parse cloudflare range %q: %w", c, err)
			}
			out = append(out, p.Masked())
		}
	}
	return out, nil
}
