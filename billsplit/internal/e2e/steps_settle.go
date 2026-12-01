package e2e

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// deleteWithBalances requires that a group with open balances cannot be deleted.
func (s *scenario) deleteWithBalances(ctx context.Context) error {
	_, err := s.u1.expectStatus(ctx, http.MethodDelete, "/api/groups/"+s.groupID, nil, http.StatusConflict)
	return err
}

// settle checks the bad settlement, then settles the exact balances.
func (s *scenario) settle(ctx context.Context) error {
	u1, u2 := s.cfg.User1.Username, s.cfg.User2.Username
	path := "/api/groups/" + s.groupID + "/settlements"
	if _, err := s.u1.expectStatus(ctx, http.MethodPost, path, settlementBody{From: u1, To: u1, Amount: 1}, http.StatusBadRequest); err != nil {
		return err
	}
	var d groupDetail
	r, err := s.u1.expectJSON(ctx, http.MethodGet, "/api/groups/"+s.groupID, nil, http.StatusOK, &d)
	if err != nil {
		return err
	}
	from, to := u1, u2
	if d.Balances[u2] < d.Balances[u1] {
		from, to = u2, u1
	}
	if d.Balances[from] >= -zeroTolerance {
		return r.errorf("no member owes money: balances %v", d.Balances)
	}
	if _, err := s.u1.expectStatus(ctx, http.MethodPost, path, settlementBody{From: from, To: to, Amount: -d.Balances[from]}, http.StatusNoContent); err != nil {
		return err
	}
	d, err = s.u1.getGroup(ctx, s.groupID)
	if err != nil {
		return err
	}
	for n, b := range d.Balances {
		if !near(b, 0) {
			return fmt.Errorf("balance of %s after settlement: want 0, got %v", n, b)
		}
	}
	if len(d.Settlements) != 0 {
		return fmt.Errorf("settlements after settlement: want none, got %+v", d.Settlements)
	}
	return nil
}

// requireNotListed requires that groupID is in no group list of the clients.
func requireNotListed(ctx context.Context, groupID string, clients ...*client) error {
	for i, c := range clients {
		list, err := c.listGroups(ctx)
		if err != nil {
			return err
		}
		for _, g := range list {
			if g.ID == groupID {
				return fmt.Errorf("group %s is still in GET /api/groups of client %d", groupID, i+1)
			}
		}
	}
	return nil
}

// leave checks that a member can leave a group and only for themselves.
func (s *scenario) leave(ctx context.Context) error {
	u1, u2 := s.cfg.User1.Username, s.cfg.User2.Username
	suffix, err := randomHex(3)
	if err != nil {
		return err
	}
	name := groupPrefix + time.Now().UTC().Format("20060102T150405") + "-" + suffix + "-leave"
	var created createdID
	if _, err := s.u1.expectJSON(ctx, http.MethodPost, "/api/groups",
		createGroupBody{Name: name, Currency: "EUR", Members: []string{u2}}, http.StatusCreated, &created); err != nil {
		return err
	}
	if created.ID == "" {
		return fmt.Errorf("POST /api/groups: no id in response")
	}
	base := "/api/groups/" + created.ID
	if _, err := s.u2.expectStatus(ctx, http.MethodDelete, base+"/members/"+u1, nil, http.StatusForbidden); err != nil {
		return err
	}
	if _, err := s.u2.expectStatus(ctx, http.MethodDelete, base+"/members/"+u2, nil, http.StatusNoContent); err != nil {
		return err
	}
	if err := requireNotListed(ctx, created.ID, s.u2); err != nil {
		return err
	}
	_, err = s.u1.expectStatus(ctx, http.MethodDelete, base, nil, http.StatusNoContent)
	return err
}

// deleteGroup deletes the main group.
func (s *scenario) deleteGroup(ctx context.Context) error {
	if _, err := s.u1.expectStatus(ctx, http.MethodDelete, "/api/groups/"+s.groupID, nil, http.StatusNoContent); err != nil {
		return err
	}
	return requireNotListed(ctx, s.groupID, s.u1, s.u2)
}

// logout logs out both users and checks that the sessions end.
func (s *scenario) logout(ctx context.Context) error {
	for i, c := range []*client{s.u1, s.u2} {
		r, err := c.expectStatus(ctx, http.MethodPost, "/api/auth/logout", nil, http.StatusNoContent)
		if err != nil {
			return fmt.Errorf("user %d: %w", i+1, err)
		}
		expired := false
		for _, ck := range (&http.Response{Header: r.header}).Cookies() {
			if ck.Name == "session" && ck.MaxAge < 0 { // net/http reports Max-Age=0 as -1
				expired = true
			}
		}
		if !expired {
			var seen []string // names and Max-Age only, never a value
			for _, ck := range (&http.Response{Header: r.header}).Cookies() {
				seen = append(seen, fmt.Sprintf("%s (Max-Age %d)", ck.Name, ck.MaxAge))
			}
			return r.errorf("user %d: no Set-Cookie that expires session: got %q", i+1, seen)
		}
		if _, err := c.expectStatus(ctx, http.MethodGet, "/api/groups", nil, http.StatusUnauthorized); err != nil {
			return fmt.Errorf("user %d after logout: %w", i+1, err)
		}
	}
	return nil
}
