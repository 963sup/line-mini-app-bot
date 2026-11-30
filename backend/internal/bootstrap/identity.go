package bootstrap

import (
	"cloud.google.com/go/firestore"
	"errors"
	accountsdb "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/firestore"
	identityline "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/line"
)

func newLineAccounts(miniProvider, botProvider string, configured bool, getClient func() (*firestore.Client, error)) (*identityline.Accounts, error) {
	if !configured || !validChannelID(miniProvider) || miniProvider != botProvider {
		return nil, errors.New("LINE account resolution requires Firestore and matching LINE provider IDs")
	}
	client, err := getClient()
	if err != nil {
		return nil, err
	}
	return &identityline.Accounts{Store: accountsdb.Accounts{Client: client}, Provider: miniProvider}, nil
}
