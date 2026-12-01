package e2e

import (
	"context"
	"net/http"
)

type registerBody struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	InviteCode string `json:"inviteCode"`
}

type inviteBody struct {
	IsAdmin bool `json:"isAdmin"`
}

// Register registers cfg.User1 as admin with adminInviteCode and cfg.User2 as
// a normal user, with checks of the invite rules. It needs an empty bucket,
// so only the local and CI test calls it. It stops after the first failed step.
func Register(ctx context.Context, cfg Config, adminInviteCode string) Report {
	s := newScenario(cfg)
	r := newRunner(s.cfg.Out)
	u1, u2 := s.cfg.User1, s.cfg.User2
	r.runAll(ctx, []step{
		{"register-admin", func(ctx context.Context) error {
			return s.register(ctx, u1, adminInviteCode, http.StatusNoContent)
		}},
		{"reuse-invite", func(ctx context.Context) error {
			reuse := Credentials{Username: u1.Username + "-reuse", Password: u1.Password}
			return s.register(ctx, reuse, adminInviteCode, http.StatusBadRequest)
		}},
		{"login-admin", func(ctx context.Context) error {
			return s.loginExpectAdmin(ctx, s.u1, u1, true)
		}},
		{"create-invite", func(ctx context.Context) error {
			code, err := s.createInvite(ctx)
			s.inviteCode = code
			return err
		}},
		{"register-user", func(ctx context.Context) error {
			return s.register(ctx, u2, s.inviteCode, http.StatusNoContent)
		}},
		{"duplicate-username", func(ctx context.Context) error {
			code, err := s.createInvite(ctx)
			if err != nil {
				return err
			}
			return s.register(ctx, u2, code, http.StatusConflict)
		}},
		{"login-user", func(ctx context.Context) error {
			return s.loginExpectAdmin(ctx, s.u2, u2, false)
		}},
		{"invite-forbidden", func(ctx context.Context) error {
			_, err := s.u2.expectStatus(ctx, http.MethodPost, "/api/admin/invites", inviteBody{IsAdmin: false}, http.StatusForbidden)
			return err
		}},
	})
	return r.report
}

// register posts a registration for creds with code and requires status want.
func (s *scenario) register(ctx context.Context, creds Credentials, code string, want int) error {
	body := registerBody{Username: creds.Username, Password: creds.Password, InviteCode: code}
	_, err := s.anon.expectStatus(ctx, http.MethodPost, "/api/auth/register", body, want)
	return err
}

// loginExpectAdmin logs in as creds with c and requires isAdmin to be wantAdmin.
func (s *scenario) loginExpectAdmin(ctx context.Context, c *client, creds Credentials, wantAdmin bool) error {
	lr, r, err := c.login(ctx, creds)
	if err != nil {
		return err
	}
	if lr.IsAdmin != wantAdmin {
		return r.mismatch("isAdmin", wantAdmin, lr.IsAdmin)
	}
	return nil
}

// createInvite creates a non-admin invite as user 1 and returns its code.
func (s *scenario) createInvite(ctx context.Context) (string, error) {
	var out struct {
		Code string `json:"code"`
	}
	r, err := s.u1.expectJSON(ctx, http.MethodPost, "/api/admin/invites", inviteBody{IsAdmin: false}, http.StatusCreated, &out)
	if err != nil {
		return "", err
	}
	if out.Code == "" {
		return "", r.errorf("code: want a code, got empty")
	}
	return out.Code, nil
}
