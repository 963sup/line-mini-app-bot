package firestore

import (
	"context"
	"errors"

	db "cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/application"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/domain"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Accounts struct{ Client *db.Client }

var _ application.Accounts = Accounts{}

type binding struct {
	UserID   string `firestore:"userId"`
	Issuer   string `firestore:"issuer"`
	Provider string `firestore:"provider"`
	Subject  string `firestore:"subject"`
}

func (a Accounts) ResolveOrCreate(ctx context.Context, external domain.ExternalIdentity) (domain.UserID, error) {
	if !external.Valid() {
		return "", domain.ErrInvalidIdentity
	}
	keys := a.Client.Collection("externalIdentities")
	ref := keys.Doc(firestorekey.Encode(external.Issuer, external.Provider, external.Subject))
	users := a.Client.Collection("users")
	candidate := uuid.NewString()
	var id domain.UserID
	err := a.Client.RunTransaction(ctx, func(_ context.Context, tx *db.Transaction) error {
		snapshot, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			if err := tx.Create(users.Doc(candidate), map[string]any{"state": "active", "createdAt": db.ServerTimestamp}); err != nil {
				return err
			}
			id = domain.UserID(candidate)
			return tx.Create(ref, binding{candidate, external.Issuer, external.Provider, external.Subject})
		}
		if err != nil {
			return err
		}
		var b binding
		if err := snapshot.DataTo(&b); err != nil {
			return err
		}
		if uuid.Validate(b.UserID) != nil || b.Issuer != external.Issuer || b.Provider != external.Provider || b.Subject != external.Subject {
			return errors.New("inconsistent identity binding")
		}
		user, err := tx.Get(users.Doc(b.UserID))
		if err != nil {
			return err
		}
		state, err := user.DataAt("state")
		if err != nil {
			return err
		}
		if state != "active" {
			return domain.ErrInactiveAccount
		}
		id = domain.UserID(b.UserID)
		return nil
	})
	if err != nil {
		return "", err
	}
	return id, nil
}
