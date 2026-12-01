package e2e

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// loginResponse is the body of POST /api/auth/login.
type loginResponse struct {
	Username string `json:"username"`
	IsAdmin  bool   `json:"isAdmin"`
}

type credentialsBody struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// login logs in as creds with c, requires 200 and the correct username, and
// returns the decoded body and the response.
func (c *client) login(ctx context.Context, creds Credentials) (loginResponse, *response, error) {
	var lr loginResponse
	r, err := c.expectJSON(ctx, http.MethodPost, "/api/auth/login",
		credentialsBody{Username: creds.Username, Password: creds.Password}, http.StatusOK, &lr)
	if err != nil {
		return lr, r, err
	}
	if lr.Username != creds.Username {
		return lr, r, r.mismatch("username", creds.Username, lr.Username)
	}
	return lr, r, nil
}

// availability checks the health probe and the frontend page.
func (s *scenario) availability(ctx context.Context) error {
	if _, err := s.anon.expectStatus(ctx, http.MethodGet, "/healthz", nil, http.StatusOK); err != nil {
		return err
	}
	r, err := s.anon.expectStatus(ctx, http.MethodGet, "/", nil, http.StatusOK)
	if err != nil {
		return err
	}
	if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		return r.mismatch("Content-Type", "text/html", ct)
	}
	return nil
}

// auth checks the rejection of calls without a session and of a wrong
// password, then logs in both users.
func (s *scenario) auth(ctx context.Context) error {
	if _, err := s.anon.expectStatus(ctx, http.MethodGet, "/api/groups", nil, http.StatusUnauthorized); err != nil {
		return err
	}
	wrong := credentialsBody{Username: s.cfg.User1.Username, Password: s.cfg.User1.Password + "x"}
	if _, err := s.anon.expectStatus(ctx, http.MethodPost, "/api/auth/login", wrong, http.StatusUnauthorized); err != nil {
		return err
	}
	for i, u := range []struct {
		c     *client
		creds Credentials
	}{{s.u1, s.cfg.User1}, {s.u2, s.cfg.User2}} {
		if _, _, err := u.c.login(ctx, u.creds); err != nil {
			return fmt.Errorf("user %d: %w", i+1, err)
		}
		if err := u.c.requireSession(ctx); err != nil {
			return fmt.Errorf("user %d: %w", i+1, err)
		}
	}
	return nil
}

// requireSession requires that the app accepts the session cookie after login.
// A Secure cookie does not travel over plain HTTP, so a wrong base URL scheme
// shows up here and not as a 401 in a later step.
func (c *client) requireSession(ctx context.Context) error {
	r, err := c.do(ctx, http.MethodGet, "/api/groups", nil)
	if err != nil {
		return err
	}
	switch r.status {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		return r.errorf("the app did not accept the session cookie after login; if the base URL uses http, use https or run the app with SECURE_COOKIE=false")
	}
	return r.mismatch("status", "200", fmt.Sprint(r.status))
}
