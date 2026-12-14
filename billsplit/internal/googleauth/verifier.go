// Package googleauth verifies Google ID tokens.
package googleauth

import (
	"context"
	"fmt"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
)

const (
	googleCertsURL    = "https://www.googleapis.com/oauth2/v3/certs"
	googleIssuer      = "https://accounts.google.com"
	googleIssuerNoURL = "accounts.google.com"
)

type verifier struct {
	v *oidc.IDTokenVerifier
}

// NewVerifier returns a verifier for Google ID tokens issued for clientID.
// It makes no network call until the first token is verified. Google uses
// both "https://accounts.google.com" and "accounts.google.com" as issuer, so
// go-oidc's single-issuer check is skipped and the issuer is checked here.
// Signature, audience and expiry checks stay with go-oidc.
func NewVerifier(ctx context.Context, clientID string) service.GoogleTokenVerifier {
	keys := oidc.NewRemoteKeySet(ctx, googleCertsURL)
	return &verifier{v: oidc.NewVerifier(googleIssuer, keys, &oidc.Config{ClientID: clientID, SkipIssuerCheck: true})}
}

func (v *verifier) Verify(ctx context.Context, idToken string) (service.GoogleIdentity, error) {
	tok, err := v.v.Verify(ctx, idToken)
	if err != nil {
		return service.GoogleIdentity{}, err
	}
	if tok.Issuer != googleIssuer && tok.Issuer != googleIssuerNoURL {
		return service.GoogleIdentity{}, fmt.Errorf("unexpected token issuer %q", tok.Issuer)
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
