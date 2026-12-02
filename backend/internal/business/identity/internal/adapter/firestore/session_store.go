package firestore

import (
	"context"
	"errors"
	"time"

	"cloud.google.com/go/firestore"
	identitydomain "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/domain"

	"github.com/963sup/line-mini-app-bot/internal/business/identity/internal/application/session"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type SessionStore struct {
	Client           *firestore.Client
	Issuer, Provider string
}

var _ session.Store = (*SessionStore)(nil)

type sessionDocument struct {
	Subject           string    `firestore:"subject,omitempty"`
	AccountID         string    `firestore:"accountId,omitempty"`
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

func (s *SessionStore) Replace(ctx context.Context, previous, key string, value session.Session) error {
	// Atomic replacement prevents issuing a new cookie while the old session remains active.
	// A retry only repeats database operations; credentials are generated before the transaction.
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.checkAuthority(tx, value, time.Time{}); err != nil {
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
			Subject: value.User.Subject, AccountID: string(value.AccountID), DisplayName: value.User.Name, ChannelID: value.ChannelID,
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

func (s *SessionStore) checkAuthority(tx *firestore.Transaction, value session.Session, issuedAt time.Time) error {
	identity := identitydomain.ExternalIdentity{Issuer: s.Issuer, Provider: s.Provider, Subject: value.User.Subject}
	if !identity.Valid() {
		return session.ErrInvalid
	}
	snapshot, err := tx.Get(bindingRef(s.Client, identity))
	if status.Code(err) == codes.NotFound {
		return session.ErrInvalid
	}
	if err != nil {
		return err
	}
	binding, err := decodeBinding(snapshot, identity)
	if err != nil {
		return err
	}
	// Both timestamps come from Firestore. A recreated or changed binding
	// cannot authorize a credential issued before that binding was written.
	if !issuedAt.IsZero() && snapshot.UpdateTime.After(issuedAt) {
		return session.ErrInvalid
	}
	accountID := identitydomain.UserID(binding.UserID)
	if value.AccountID != accountID {
		return session.ErrInvalid
	}
	if err := s.requireActiveAccount(tx, binding.UserID); err != nil {
		return err
	}
	return nil
}

func (s *SessionStore) Get(ctx context.Context, key, channel string, now time.Time) (session.Session, error) {
	var result session.Session
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snapshot, err := tx.Get(s.Client.Collection("sessions").Doc(key))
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
		if !value.ValidAt(now, channel) {
			return session.ErrInvalid
		}
		if err := s.checkAuthority(tx, value, snapshot.CreateTime); err != nil {
			return err
		}
		result = value
		return nil
	}, firestore.ReadOnly)
	if err != nil {
		return session.Session{}, err
	}
	return result, nil
}

func decodeSession(snapshot *firestore.DocumentSnapshot) (session.Session, error) {
	var doc sessionDocument
	if err := snapshot.DataTo(&doc); err != nil {
		return session.Session{}, errors.New("invalid session document")
	}
	// Retain the v2 revocation envelope for rollback. Only documents
	// containing the new identity fields can authenticate.
	if doc.SchemaVersion != 2 || doc.Subject == "" || !identitydomain.ValidUserID(doc.AccountID) ||
		doc.AbsoluteExpiresAt.IsZero() || doc.LastRenewedAt.IsZero() || doc.Revision < 1 ||
		doc.ExpiresAt.After(doc.AbsoluteExpiresAt) {
		return session.Session{}, session.ErrInvalid
	}
	return session.Session{
		AccountID: identitydomain.UserID(doc.AccountID),
		User:      session.User{Subject: doc.Subject, Name: doc.DisplayName}, ChannelID: doc.ChannelID,
		CreatedAt: doc.CreatedAt, ExpiresAt: doc.ExpiresAt, CSRFHash: doc.CSRFHash,
		AbsoluteExpiresAt: doc.AbsoluteExpiresAt, LastRenewedAt: doc.LastRenewedAt, Revision: doc.Revision,
	}, nil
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
		value, changed, err := value.Renew(now(), channel, csrf)
		if err != nil {
			return err
		}
		if err := s.checkAuthority(tx, value, snapshot.CreateTime); err != nil {
			return err
		}
		if string(value.AccountID) != accountID {
			return session.ErrInvalid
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
		// Revocation only needs the stable credential envelope. A reader
		// that cannot authenticate a newer schema can still revoke it.
		var envelope struct {
			ChannelID string `firestore:"channelID"`
			CSRFHash  string `firestore:"csrfTokenHash"`
		}
		if err := snap.DataTo(&envelope); err != nil {
			return err
		}
		value := session.Session{ChannelID: envelope.ChannelID, CSRFHash: envelope.CSRFHash}
		if err := value.AuthorizeRevocation(channel, csrf); err != nil {
			return err
		}
		return tx.Delete(ref)
	})
}
