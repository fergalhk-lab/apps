package service

import "context"

// GoogleIdentity is the verified identity extracted from a Google ID token.
type GoogleIdentity struct {
	Sub           string
	Email         string
	EmailVerified bool
}

// GoogleTokenVerifier validates a Google ID token and returns the identity it carries.
type GoogleTokenVerifier interface {
	Verify(ctx context.Context, idToken string) (GoogleIdentity, error)
}
