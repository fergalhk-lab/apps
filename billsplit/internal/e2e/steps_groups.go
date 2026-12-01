package e2e

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
)

const (
	// groupPrefix starts the name of every group that the scenario creates.
	groupPrefix = "e2e-"
	// zeroTolerance is the largest absolute balance that counts as zero.
	zeroTolerance = 1e-9
	// providerAttempts and providerDelay control the call to the rate provider.
	providerAttempts = 3
	providerDelay    = 2 * time.Second
)

// groupSummary is one entry of GET /api/groups.
type groupSummary struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Currency   string  `json:"currency"`
	NetBalance float64 `json:"netBalance"`
}

// settlementSuggestion is one suggested settlement in GET /api/groups/{id}.
type settlementSuggestion struct {
	From   string  `json:"from"`
	To     string  `json:"to"`
	Amount float64 `json:"amount"`
}

// groupDetail is the body of GET /api/groups/{id}.
type groupDetail struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Members     []string               `json:"members"`
	Currency    string                 `json:"currency"`
	Balances    map[string]float64     `json:"balances"`
	Settlements []settlementSuggestion `json:"settlements"`
}

type createdID struct {
	ID string `json:"id"`
}

type createGroupBody struct {
	Name     string   `json:"name"`
	Currency string   `json:"currency"`
	Members  []string `json:"members"`
}

// randomHex returns n random bytes as 2n hex characters.
func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// randomUUID returns a random version 4 UUID.
func randomUUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

// near reports whether got and want differ by at most zeroTolerance.
func near(got, want float64) bool {
	return math.Abs(got-want) <= zeroTolerance
}

func (c *client) getGroup(ctx context.Context, id string) (groupDetail, error) {
	var d groupDetail
	_, err := c.expectJSON(ctx, http.MethodGet, "/api/groups/"+id, nil, http.StatusOK, &d)
	return d, err
}

func (c *client) listGroups(ctx context.Context) ([]groupSummary, error) {
	var l []groupSummary
	_, err := c.expectJSON(ctx, http.MethodGet, "/api/groups", nil, http.StatusOK, &l)
	return l, err
}

// requireBalances requires the balance of each username in want.
func requireBalances(r *response, got map[string]float64, want map[string]float64) error {
	for name, w := range want {
		if g, ok := got[name]; !ok || !near(g, w) {
			return r.mismatch("balance of "+name, w, got[name])
		}
	}
	return nil
}

// settleAndDelete settles the exact balances of the group, then deletes it.
// Each member with a balance below -1e-9 pays the member with the largest
// positive balance the exact absolute amount.
func settleAndDelete(ctx context.Context, c *client, groupID string) error {
	d, err := c.getGroup(ctx, groupID)
	if err != nil {
		return err
	}
	creditor, best := "", 0.0
	for name, b := range d.Balances {
		if b > best {
			creditor, best = name, b
		}
	}
	for name, b := range d.Balances {
		if b >= -zeroTolerance {
			continue
		}
		if creditor == "" {
			return fmt.Errorf("group %s: balance of %s is %v but no member is owed", groupID, name, b)
		}
		body := settlementBody{From: name, To: creditor, Amount: -b}
		if _, err := c.expectStatus(ctx, http.MethodPost, "/api/groups/"+groupID+"/settlements", body, http.StatusNoContent); err != nil {
			return err
		}
	}
	_, err = c.expectStatus(ctx, http.MethodDelete, "/api/groups/"+groupID, nil, http.StatusNoContent)
	return err
}

type settlementBody struct {
	From   string  `json:"from"`
	To     string  `json:"to"`
	Amount float64 `json:"amount"`
}

// cleanupOldRuns settles and deletes each group of c whose name starts with
// "e2e-".
func cleanupOldRuns(ctx context.Context, c *client) error {
	groups, err := c.listGroups(ctx)
	if err != nil {
		return err
	}
	for _, g := range groups {
		if !strings.HasPrefix(g.Name, groupPrefix) {
			continue
		}
		if err := settleAndDelete(ctx, c, g.ID); err != nil {
			return fmt.Errorf("group %q: %w", g.Name, err)
		}
	}
	return nil
}

func (s *scenario) cleanupOldRuns(ctx context.Context) error {
	return cleanupOldRuns(ctx, s.u1)
}

// users checks that GET /api/users lists both users.
func (s *scenario) users(ctx context.Context) error {
	var body struct {
		Users []struct {
			ID string `json:"id"`
		} `json:"users"`
	}
	r, err := s.u1.expectJSON(ctx, http.MethodGet, "/api/users", nil, http.StatusOK, &body)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, u := range body.Users {
		have[u.ID] = true
	}
	for _, name := range []string{s.cfg.User1.Username, s.cfg.User2.Username} {
		if !have[name] {
			return r.mismatch("users", "contains "+name, body.Users)
		}
	}
	return nil
}

// exchangeRates checks the app's rates and fetches the provider's rates for
// the foreign currency check. A failed provider fetch does not fail the step.
func (s *scenario) exchangeRates(ctx context.Context) error {
	var body struct {
		Base      string             `json:"base"`
		Rates     map[string]float64 `json:"rates"`
		UpdatedAt time.Time          `json:"updatedAt"`
	}
	r, err := s.u1.expectJSON(ctx, http.MethodGet, "/api/currencies", nil, http.StatusOK, &body)
	if err != nil {
		return err
	}
	if body.Base != "USD" {
		return r.mismatch("base", "USD", body.Base)
	}
	for _, cur := range []string{"USD", "EUR"} {
		if _, ok := body.Rates[cur]; !ok {
			return r.errorf("rates has no %s", cur)
		}
	}
	if age := time.Since(body.UpdatedAt); age > s.cfg.FXMaxAge {
		return r.errorf("rates are %s old, maximum %s (updatedAt %s)", age.Round(time.Minute), s.cfg.FXMaxAge, body.UpdatedAt)
	}
	s.providerRates, s.providerErr = fetchProviderRates(ctx, &http.Client{Timeout: requestTimeout}, s.cfg.ProviderURL, providerAttempts, providerDelay)
	return nil
}

// group creates the main group and checks the group routes.
func (s *scenario) group(ctx context.Context) error {
	u1, u2 := s.cfg.User1.Username, s.cfg.User2.Username
	suffix, err := randomHex(3)
	if err != nil {
		return err
	}
	name := groupPrefix + time.Now().UTC().Format("20060102T150405") + "-" + suffix
	var created createdID
	if _, err := s.u1.expectJSON(ctx, http.MethodPost, "/api/groups",
		createGroupBody{Name: name, Currency: "EUR", Members: []string{u2}}, http.StatusCreated, &created); err != nil {
		return err
	}
	if created.ID == "" {
		return fmt.Errorf("POST /api/groups: no id in response")
	}
	s.groupID = created.ID

	unknown, err := randomHex(3)
	if err != nil {
		return err
	}
	if _, err := s.u1.expectStatus(ctx, http.MethodPost, "/api/groups",
		createGroupBody{Name: name + "-bad", Currency: "EUR", Members: []string{"e2e-no-such-user-" + unknown}}, http.StatusBadRequest); err != nil {
		return err
	}

	for i, c := range []*client{s.u1, s.u2} {
		list, err := c.listGroups(ctx)
		if err != nil {
			return err
		}
		found := false
		for _, g := range list {
			if g.ID != created.ID {
				continue
			}
			found = true
			if g.Name != name || g.Currency != "EUR" || !near(g.NetBalance, 0) {
				return fmt.Errorf("user %d: group in list is %+v, want name %q, EUR, netBalance 0", i+1, g, name)
			}
		}
		if !found {
			return fmt.Errorf("user %d: group %s is not in GET /api/groups", i+1, created.ID)
		}
	}

	d, err := s.u1.getGroup(ctx, created.ID)
	if err != nil {
		return err
	}
	if len(d.Members) != 2 || !contains(d.Members, u1) || !contains(d.Members, u2) {
		return fmt.Errorf("group members: want %s and %s, got %v", u1, u2, d.Members)
	}
	if len(d.Balances) != 2 {
		return fmt.Errorf("group balances: want 2 entries, got %v", d.Balances)
	}
	for n, b := range d.Balances {
		if !near(b, 0) {
			return fmt.Errorf("balance of %s: want 0, got %v", n, b)
		}
	}
	return nil
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}
