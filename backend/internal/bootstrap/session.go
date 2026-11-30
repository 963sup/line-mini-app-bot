package bootstrap

import (
	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication/session"
	sessiondb "github.com/963sup/line-mini-app-bot/internal/platform/authentication/session/firestore"
)

func newSessions(firestoreConfigured bool, getFirestore func() (*firestore.Client, error), channel string) (*session.Service, error) {
	if !firestoreConfigured || channel == "" {
		return nil, nil
	}
	client, err := getFirestore()
	if err != nil {
		return nil, err
	}
	store := &sessiondb.Store{Client: client}
	return session.New(store, channel), nil
}
