package firestore

import (
	"context"
	"errors"

	"cloud.google.com/go/firestore"
	identityapp "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/application"
	identitydomain "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/domain"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Accounts struct{ Client *firestore.Client }

var _ identityapp.Accounts = Accounts{}

// ActiveInTransaction reads the same account state used for sign-in.
func (a Accounts) ActiveInTransaction(tx *firestore.Transaction, id string) (bool, error) {
	if !identitydomain.ValidUserID(id) {
		return false, nil
	}
	doc, err := tx.Get(a.Client.Collection("users").Doc(id))
	if status.Code(err) == codes.NotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	state, err := doc.DataAt("state")
	return state == "active" && err == nil, err
}

type binding struct {
	UserID   string `firestore:"userId"`
	Issuer   string `firestore:"issuer"`
	Provider string `firestore:"provider"`
	Subject  string `firestore:"subject"`
}

func (a Accounts) ResolveOrCreate(ctx context.Context, external identitydomain.ExternalIdentity) (identitydomain.UserID, error) {
	if !external.Valid() {
		return "", identitydomain.ErrInvalidIdentity
	}
	ref := bindingRef(a.Client, external)
	users := a.Client.Collection("users")
	candidate := uuid.NewString()
	var id identitydomain.UserID
	err := a.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snapshot, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			if err := tx.Create(users.Doc(candidate), map[string]any{"state": "active", "createdAt": firestore.ServerTimestamp}); err != nil {
				return err
			}
			id = identitydomain.UserID(candidate)
			return tx.Create(ref, binding{candidate, external.Issuer, external.Provider, external.Subject})
		}
		if err != nil {
			return err
		}
		b, err := decodeBinding(snapshot, external)
		if err != nil {
			return err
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
			return identitydomain.ErrInactiveAccount
		}
		id = identitydomain.UserID(b.UserID)
		return nil
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func bindingRef(client *firestore.Client, identity identitydomain.ExternalIdentity) *firestore.DocumentRef {
	return client.Collection("externalIdentities").Doc(firestorekey.Encode(identity.Issuer, identity.Provider, identity.Subject))
}

func decodeBinding(snapshot *firestore.DocumentSnapshot, identity identitydomain.ExternalIdentity) (binding, error) {
	var b binding
	if err := snapshot.DataTo(&b); err != nil {
		return binding{}, err
	}
	if !identitydomain.ValidUserID(b.UserID) || b.Issuer != identity.Issuer || b.Provider != identity.Provider || b.Subject != identity.Subject {
		return binding{}, errors.New("inconsistent identity binding")
	}
	return b, nil
}

// ExternalSubject returns the active account's bound identifier in the requested provider.
func (a Accounts) ExternalSubject(ctx context.Context, id identitydomain.UserID, issuer, provider string) (string, error) {
	if !identitydomain.ValidUserID(string(id)) {
		return "", identitydomain.ErrInvalidIdentity
	}
	var subject string
	err := a.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		user, err := tx.Get(a.Client.Collection("users").Doc(string(id)))
		if err != nil {
			return err
		}
		state, err := user.DataAt("state")
		if err != nil {
			return err
		}
		if state != "active" {
			return identitydomain.ErrInactiveAccount
		}
		rows, err := tx.Documents(a.Client.Collection("externalIdentities").Where("userId", "==", string(id)).Where("issuer", "==", issuer).Where("provider", "==", provider).Limit(2)).GetAll()
		if err != nil {
			return err
		}
		subject = ""
		for _, row := range rows {
			var b binding
			if err := row.DataTo(&b); err != nil {
				return err
			}
			if b.Issuer != issuer || b.Provider != provider {
				continue
			}
			if subject != "" || b.Subject == "" || b.UserID != string(id) || row.Ref.ID != firestorekey.Encode(issuer, provider, b.Subject) {
				return identitydomain.ErrInvalidIdentity
			}
			subject = b.Subject
		}
		if subject == "" {
			return identitydomain.ErrInvalidIdentity
		}
		return nil
	}, firestore.ReadOnly)
	if err != nil {
		return "", err
	}
	return subject, nil
}
