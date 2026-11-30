package bootstrap

import (
	"context"
	"errors"

	db "cloud.google.com/go/firestore"
	accountsdb "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/domain"
)

// During migration both entry points retain their historical public and membership keys.
func accountCheck(miniProvider, botProvider string, configured bool, getClient func() (*db.Client, error)) (func(context.Context, string) (bool, error), error) {
	if miniProvider == "" && botProvider == "" {
		return nil, nil
	}
	if !configured || !validChannelID(miniProvider) || !validChannelID(botProvider) || miniProvider != botProvider {
		return nil, errors.New("paired identity resolution requires Firestore and matching configured LINE provider IDs")
	}
	client, err := getClient()
	if err != nil {
		return nil, err
	}
	store := accountsdb.Accounts{Client: client}
	check := func(ctx context.Context, subject string) (bool, error) {
		_, err := store.ResolveOrCreate(ctx, domain.ExternalIdentity{Issuer: "https://access.line.me", Provider: miniProvider, Subject: subject})
		if errors.Is(err, domain.ErrInactiveAccount) {
			return false, nil
		}
		return err == nil, err
	}
	return check, nil
}
