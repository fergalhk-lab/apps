package testutil

import (
	"context"
	"errors"
	"sync"

	"github.com/fergalhk-lab/apps/billsplit/internal/service"
)

// FakeGoogleVerifier is a service.GoogleTokenVerifier for tests. Tokens
// registered with Set return the given identity. The token "invalid" fails.
// Any other token t yields Sub "sub-"+t and Email t+"@example.com", verified.
type FakeGoogleVerifier struct {
	mu         sync.Mutex
	identities map[string]service.GoogleIdentity
}

func NewFakeGoogleVerifier() *FakeGoogleVerifier {
	return &FakeGoogleVerifier{identities: map[string]service.GoogleIdentity{}}
}

func (f *FakeGoogleVerifier) Set(token string, id service.GoogleIdentity) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.identities[token] = id
}

func (f *FakeGoogleVerifier) Verify(_ context.Context, token string) (service.GoogleIdentity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id, ok := f.identities[token]; ok {
		return id, nil
	}
	if token == "invalid" {
		return service.GoogleIdentity{}, errors.New("invalid google token")
	}
	return service.GoogleIdentity{Sub: "sub-" + token, Email: token + "@example.com", EmailVerified: true}, nil
}
