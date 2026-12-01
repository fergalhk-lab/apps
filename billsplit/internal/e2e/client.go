package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"time"
)

const (
	requestTimeout = 15 * time.Second
	// maxBodyInError is the number of response body bytes in an error text.
	maxBodyInError = 200
	// maxBodyRead limits how much of a response body the client reads.
	maxBodyRead = 1 << 20
)

// joinURL joins the base URL and an absolute path. A slash at the end of
// base is permitted.
func joinURL(base, path string) string {
	return strings.TrimRight(base, "/") + path
}

// client sends requests to the app. A client with a cookie jar keeps the
// session of one user.
type client struct {
	hc   *http.Client
	base string
}

// newClient returns a client for baseURL. With withJar, the client keeps
// cookies in its own jar.
func newClient(baseURL string, withJar bool) *client {
	hc := &http.Client{Timeout: requestTimeout}
	if withJar {
		// cookiejar.New returns an error only for a bad PublicSuffixList.
		jar, _ := cookiejar.New(nil)
		hc.Jar = jar
	}
	return &client{hc: hc, base: baseURL}
}

// response is a response with its body read.
type response struct {
	method string
	path   string
	status int
	header http.Header
	body   []byte
}

// errorf returns an error whose text holds the request, msg and the body cut
// to maxBodyInError bytes.
func (r *response) errorf(format string, args ...any) error {
	body := r.body
	cut := ""
	if len(body) > maxBodyInError {
		body = body[:maxBodyInError]
		cut = "..."
	}
	return fmt.Errorf("%s %s: %s; body: %q%s", r.method, r.path, fmt.Sprintf(format, args...), bytes.TrimSpace(body), cut)
}

// mismatch returns an error for a value that differs from the expected one.
func (r *response) mismatch(what string, want, got any) error {
	return r.errorf("%s: want %v, got %v", what, want, got)
}

// do sends a request with in encoded as JSON (no body if in is nil) and
// reads the response.
func (c *client) do(ctx context.Context, method, path string, in any) (*response, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, fmt.Errorf("%s %s: encode request: %w", method, path, err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, joinURL(c.base, path), body)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyRead))
	if err != nil {
		return nil, fmt.Errorf("%s %s: read body: %w", method, path, err)
	}
	return &response{method: method, path: path, status: resp.StatusCode, header: resp.Header, body: b}, nil
}

// expectStatus sends a request and requires the status want.
func (c *client) expectStatus(ctx context.Context, method, path string, in any, want int) (*response, error) {
	r, err := c.do(ctx, method, path, in)
	if err != nil {
		return nil, err
	}
	if r.status != want {
		return r, r.mismatch("status", want, r.status)
	}
	return r, nil
}

// expectJSON sends a request, requires the status want and decodes the
// response body into out.
func (c *client) expectJSON(ctx context.Context, method, path string, in any, want int, out any) (*response, error) {
	r, err := c.expectStatus(ctx, method, path, in, want)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(r.body, out); err != nil {
		return r, r.errorf("decode response: %v", err)
	}
	return r, nil
}
