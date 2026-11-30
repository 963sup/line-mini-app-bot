package application

import (
	"context"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/domain"
)

// Accounts resolves an existing active binding or creates the account and first binding atomically.
type Accounts interface {
	ResolveOrCreate(context.Context, domain.ExternalIdentity) (domain.UserID, error)
	ExternalSubject(ctx context.Context, id domain.UserID, issuer, provider string) (string, error)
}
