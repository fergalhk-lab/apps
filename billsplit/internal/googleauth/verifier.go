// Package googleauth verifies Google ID tokens.
package googleauth

import (
	"context"
	"fmt"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
)

const (
	googleCertsURL    = "https://www.googleapis.com/oauth2/v3/certs"
	googleIssuer      = "https://accounts.google.com"
	googleIssuerNoURL = "accounts.google.com"
)

type verifier struct {
	primary   *oidc.IDTokenVerifier
	secondary *oidc.IDTokenVerifier
}

// NewVerifier returns a verifier for Google ID tokens issued for clientID.
// It makes no network call until the first token is verified. Google uses
// both "https://accounts.google.com" and "accounts.google.com" as issuer, so
// both are accepted.
func NewVerifier(ctx context.Context, clientID string) service.GoogleTokenVerifier {
	keys := oidc.NewRemoteKeySet(ctx, googleCertsURL)
	cfg := &oidc.Config{ClientID: clientID}
	return &verifier{
		primary:   oidc.NewVerifier(googleIssuer, keys, cfg),
		secondary: oidc.NewVerifier(googleIssuerNoURL, keys, cfg),
	}
}

func (v *verifier) Verify(ctx context.Context, idToken string) (service.GoogleIdentity, error) {
	tok, err := v.primary.Verify(ctx, idToken)
	if err != nil && strings.Contains(err.Error(), "issued by a different provider") {
		tok, err = v.secondary.Verify(ctx, idToken)
	}
	if err != nil {
		return service.GoogleIdentity{}, err
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}
	if err := tok.Claims(&claims); err != nil {
		return service.GoogleIdentity{}, fmt.Errorf("decode claims: %w", err)
	}
	return service.GoogleIdentity{Sub: tok.Subject, Email: claims.Email, EmailVerified: claims.EmailVerified}, nil
}
