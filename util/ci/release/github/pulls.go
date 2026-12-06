// Package github is a minimal GitHub REST client for pull requests.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const maxErrBody = 512

// PR is the subset of a pull request that the release command needs.
type PR struct {
	Number int
	Body   string
}

// Client talks to the GitHub REST API using a bearer token.
type Client struct {
	BaseURL string // e.g. https://api.github.com (no trailing slash)
	Token   string
	HTTP    *http.Client // nil means http.DefaultClient
}

// FindOpen returns the open pull request whose head is owner:branch, or nil.
func (c *Client) FindOpen(ctx context.Context, owner, repo, branch string) (*PR, error) {
	q := url.Values{}
	q.Set("head", owner+":"+branch)
	q.Set("state", "open")
	path := fmt.Sprintf("/repos/%s/%s/pulls", owner, repo)
	var out []struct {
		Number int    `json:"number"`
		Body   string `json:"body"`
	}
	if err := c.do(ctx, http.MethodGet, path, q, nil, &out); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	return &PR{Number: out[0].Number, Body: out[0].Body}, nil
}

// Create opens a pull request from branch into base.
func (c *Client) Create(ctx context.Context, owner, repo, title, branch, base, body string) error {
	path := fmt.Sprintf("/repos/%s/%s/pulls", owner, repo)
	return c.do(ctx, http.MethodPost, path, nil, map[string]string{
		"title": title, "head": branch, "base": base, "body": body,
	}, nil)
}

// UpdateBody replaces the body of a pull request.
func (c *Client) UpdateBody(ctx context.Context, owner, repo string, number int, body string) error {
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d", owner, repo, number)
	return c.do(ctx, http.MethodPatch, path, nil, map[string]string{"body": body}, nil)
}

// Close comments on a pull request and then closes it.
func (c *Client) Close(ctx context.Context, owner, repo string, number int, comment string) error {
	cpath := fmt.Sprintf("/repos/%s/%s/issues/%d/comments", owner, repo, number)
	if err := c.do(ctx, http.MethodPost, cpath, nil, map[string]string{"body": comment}, nil); err != nil {
		return err
	}
	ppath := fmt.Sprintf("/repos/%s/%s/pulls/%d", owner, repo, number)
	return c.do(ctx, http.MethodPatch, ppath, nil, map[string]string{"state": "closed"}, nil)
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("%s %s: encode body: %w", method, path, err)
		}
		body = bytes.NewReader(b)
	}
	u := c.BaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		// Do's error embeds the full URL (no headers); report only method and path.
		return fmt.Errorf("%s %s: request failed: %w", method, path, urlErrCause(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		excerpt, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrBody))
		return fmt.Errorf("%s %s: status %d: %s", method, path, resp.StatusCode, excerpt)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("%s %s: decode response: %w", method, path, err)
		}
	}
	return nil
}

func urlErrCause(err error) error {
	if ue, ok := err.(*url.Error); ok {
		return ue.Err
	}
	return err
}
