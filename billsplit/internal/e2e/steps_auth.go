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
	if _, _, err := s.u1.login(ctx, s.cfg.User1); err != nil {
		return fmt.Errorf("user 1: %w", err)
	}
	if _, _, err := s.u2.login(ctx, s.cfg.User2); err != nil {
		return fmt.Errorf("user 2: %w", err)
	}
	return nil
}
