package application

import (
	"context"

	identitydomain "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/domain"
)

// Accounts resolves an existing active binding or creates the account and first binding atomically.
type Accounts interface {
	ResolveOrCreate(context.Context, identitydomain.ExternalIdentity) (identitydomain.UserID, error)
	ExternalSubject(ctx context.Context, id identitydomain.UserID, issuer, provider string) (string, error)
}
