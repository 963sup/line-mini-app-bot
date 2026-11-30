package bootstrap

import (
	"context"
	"errors"

	db "cloud.google.com/go/firestore"
	accountsdb "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/firestore"
	identityapp "github.com/963sup/line-mini-app-bot/internal/business/identity/application"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
)

const lineIssuer = "https://access.line.me"

type lineAccounts struct {
	store    identityapp.Accounts
	provider string
}

func newLineAccounts(miniProvider, botProvider string, configured bool, getClient func() (*db.Client, error)) (*lineAccounts, error) {
	if !configured || !validChannelID(miniProvider) || miniProvider != botProvider {
		return nil, errors.New("LINE account resolution requires Firestore and matching LINE provider IDs")
	}
	client, err := getClient()
	if err != nil {
		return nil, err
	}
	return &lineAccounts{accountsdb.Accounts{Client: client}, miniProvider}, nil
}

func (a *lineAccounts) resolve(ctx context.Context, subject string) (string, error) {
	if !lineid.ValidUser(subject) {
		return "", authentication.ErrAccountDenied
	}
	id, err := a.store.ResolveOrCreate(ctx, domain.ExternalIdentity{Issuer: lineIssuer, Provider: a.provider, Subject: subject})
	if errors.Is(err, domain.ErrInvalidIdentity) || errors.Is(err, domain.ErrInactiveAccount) {
		return "", authentication.ErrAccountDenied
	}
	return string(id), err
}
func (a *lineAccounts) subject(ctx context.Context, id string) (string, error) {
	return a.store.ExternalSubject(ctx, domain.UserID(id), lineIssuer, a.provider)
}
