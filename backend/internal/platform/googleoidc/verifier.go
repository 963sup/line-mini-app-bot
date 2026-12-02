package googleoidc

import (
	"context"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"google.golang.org/api/idtoken"
)

type Verifier struct{ Audience, Email string }

func (v Verifier) Expiry(ctx context.Context, raw string) (time.Time, error) {
	if v.Audience == "" || v.Email == "" {
		return time.Time{}, authentication.ErrRejectedToken
	}
	claims, err := idtoken.Validate(ctx, raw, v.Audience)
	if err != nil || claims == nil || (claims.Issuer != "accounts.google.com" && claims.Issuer != "https://accounts.google.com") || claims.Claims["email"] != v.Email || claims.Claims["email_verified"] != true {
		return time.Time{}, authentication.ErrRejectedToken
	}
	return time.Unix(claims.Expires, 0), nil
}

func (v Verifier) Verify(ctx context.Context, raw string) error {
	expiry, err := v.Expiry(ctx, raw)
	if err != nil || !expiry.After(time.Now()) {
		return authentication.ErrRejectedToken
	}
	return nil
}
