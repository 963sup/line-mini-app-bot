package firestore

import (
	"context"
	"errors"
	"time"

	"cloud.google.com/go/firestore"
	identitydomain "github.com/963sup/line-mini-app-bot/internal/business/identity/domain"

	"github.com/963sup/line-mini-app-bot/internal/business/identity/application/session"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type SessionStore struct{ Client *firestore.Client }

var _ session.Store = (*SessionStore)(nil)

type sessionDocument struct {
	UserID            string    `firestore:"userID"`
	DisplayName       string    `firestore:"displayName"`
	ChannelID         string    `firestore:"channelID"`
	CreatedAt         time.Time `firestore:"createdAt"`
	ExpiresAt         time.Time `firestore:"expiresAt"`
	CSRFHash          string    `firestore:"csrfTokenHash"`
	AbsoluteExpiresAt time.Time `firestore:"absoluteExpiresAt,omitempty"`
	LastRenewedAt     time.Time `firestore:"lastRenewedAt,omitempty"`
	Revision          int64     `firestore:"revision,omitempty"`
	SchemaVersion     int       `firestore:"schemaVersion"`
}

func (s *SessionStore) Replace(ctx context.Context, previous, key, accountID string, value session.Session) error {
	// Atomic replacement prevents issuing a new cookie while the old session remains active.
	// A retry only repeats database operations; credentials are generated before the transaction.
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.requireActiveAccount(tx, accountID); err != nil {
			return err
		}
		var replaced *firestore.DocumentRef
		if previous != "" {
			ref := s.Client.Collection("sessions").Doc(previous)
			snapshot, err := tx.Get(ref)
			if err == nil {
				channel, err := snapshot.DataAt("channelID")
				if err != nil {
					return err
				}
				if channel == value.ChannelID {
					replaced = ref
				}
			} else if status.Code(err) != codes.NotFound {
				return err
			}
		}
		if err := tx.Create(s.Client.Collection("sessions").Doc(key), sessionDocument{
			UserID: value.User.ID, DisplayName: value.User.Name, ChannelID: value.ChannelID,
			CreatedAt: value.CreatedAt, ExpiresAt: value.ExpiresAt, CSRFHash: value.CSRFHash, SchemaVersion: 2,
			AbsoluteExpiresAt: value.AbsoluteExpiresAt, LastRenewedAt: value.LastRenewedAt, Revision: value.Revision,
		}); err != nil {
			return err
		}
		if replaced != nil {
			return tx.Delete(replaced)
		}
		return nil
	})
}

func (s *SessionStore) requireActiveAccount(tx *firestore.Transaction, accountID string) error {
	if !identitydomain.ValidUserID(accountID) {
		return session.ErrInvalid
	}
	doc, err := tx.Get(s.Client.Collection("users").Doc(accountID))
	if status.Code(err) == codes.NotFound {
		return session.ErrInvalid
	}
	if err != nil {
		return err
	}
	state, err := doc.DataAt("state")
	if err != nil {
		return err
	}
	if state != "active" {
		return identitydomain.ErrInactiveAccount
	}
	return nil
}

func (s *SessionStore) Get(ctx context.Context, key string) (session.Session, error) {
	snapshot, err := s.Client.Collection("sessions").Doc(key).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return session.Session{}, session.ErrInvalid
	}
	if err != nil {
		return session.Session{}, err
	}
	return decodeSession(snapshot)
}

func decodeSession(snapshot *firestore.DocumentSnapshot) (session.Session, error) {
	var doc sessionDocument
	if err := snapshot.DataTo(&doc); err != nil {
		return session.Session{}, errors.New("invalid session document")
	}
	if doc.SchemaVersion != 1 && doc.SchemaVersion != 2 {
		return session.Session{}, session.ErrInvalid
	}
	if doc.SchemaVersion == 2 && (doc.AbsoluteExpiresAt.IsZero() || doc.LastRenewedAt.IsZero() || doc.Revision < 1 || doc.ExpiresAt.After(doc.AbsoluteExpiresAt)) {
		return session.Session{}, session.ErrInvalid
	}
	value := session.Session{
		User: session.User{ID: doc.UserID, Name: doc.DisplayName}, ChannelID: doc.ChannelID,
		CreatedAt: doc.CreatedAt, ExpiresAt: doc.ExpiresAt, CSRFHash: doc.CSRFHash,
	}
	if doc.SchemaVersion == 2 {
		value.AbsoluteExpiresAt, value.LastRenewedAt, value.Revision = doc.AbsoluteExpiresAt, doc.LastRenewedAt, doc.Revision
	}
	return value, nil
}

// Renew reads before updating and never upserts, so a deleted session cannot be resurrected.
func (s *SessionStore) Renew(ctx context.Context, key, channel, csrf, accountID string, now func() time.Time) (session.Session, error) {
	var result session.Session
	ref := s.Client.Collection("sessions").Doc(key)
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snapshot, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return session.ErrInvalid
		}
		if err != nil {
			return err
		}
		value, err := decodeSession(snapshot)
		if err != nil {
			return err
		}
		if err := s.requireActiveAccount(tx, accountID); err != nil {
			return err
		}
		value, changed, err := value.Renew(now(), channel, csrf)
		if err != nil {
			return err
		}
		if changed {
			if err := tx.Update(ref, []firestore.Update{
				{Path: "expiresAt", Value: value.ExpiresAt},
				{Path: "lastRenewedAt", Value: value.LastRenewedAt},
				{Path: "revision", Value: value.Revision},
			}); err != nil {
				return err
			}
		}
		result = value
		return nil
	})
	if err != nil {
		return session.Session{}, err
	}
	return result, nil
}

func (s *SessionStore) Revoke(ctx context.Context, key, channel, csrf string) error {
	ref := s.Client.Collection("sessions").Doc(key)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if status.Code(err) == codes.NotFound {
			return nil
		}
		if err != nil {
			return err
		}
		value, err := decodeSession(snap)
		if errors.Is(err, session.ErrInvalid) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := value.AuthorizeRevocation(channel, csrf); err != nil {
			return err
		}
		return tx.Delete(ref)
	})
}
