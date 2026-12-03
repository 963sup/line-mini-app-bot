package firestore

import (
	"cloud.google.com/go/firestore"
	"context"
	"errors"
	"fmt"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type profileDocument struct {
	DisplayName string `firestore:"displayName"`
	Handle      string `firestore:"handle"`
	Bio         string `firestore:"bio"`
	Visible     bool   `firestore:"visible"`
	Revision    int64  `firestore:"revision"`
}

func (p profileDocument) profile() domain.Profile {
	return domain.Profile{Attribution: domain.Attribution{DisplayName: p.DisplayName, Handle: p.Handle}, Bio: p.Bio, Visible: p.Visible, Revision: p.Revision}
}

type accountProfile struct {
	Preferences *preferenceDocument `firestore:"preferences"`
	State       string              `firestore:"state"`
	Profile     profileDocument     `firestore:"profile"`
}

func (a Accounts) Byline(tx *firestore.Transaction, reader, author string) (*domain.Attribution, error) {
	if !domain.ValidUserID(reader) || !domain.ValidUserID(author) {
		return nil, nil
	}
	active, err := a.ActiveInTransaction(tx, reader)
	if err != nil || !active {
		return nil, err
	}
	user, err := a.accountProfile(tx, author)
	if errors.Is(err, domain.ErrInactiveAccount) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return user.Profile.profile().Byline(active, true), nil
}

// UpdateProfile takes the authenticated account as its only target.
func (a Accounts) UpdateProfile(ctx context.Context, actor string, expected int64, next domain.Profile) error {
	next.Revision = expected + 1
	if !domain.ValidUserID(actor) || !next.Valid() {
		return domain.ErrInvalidProfile
	}
	ref := a.Client.Collection("users").Doc(actor)
	key := a.Client.Collection("profileHandles").Doc(next.Handle)
	return a.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		user, err := a.accountProfile(tx, actor)
		if err != nil {
			return err
		}
		if user.Profile.Revision != expected {
			return domain.ErrProfileConflict
		}
		owner, err := tx.Get(key)
		switch status.Code(err) {
		case codes.NotFound:
			if err = tx.Create(key, map[string]string{"userId": actor}); err != nil {
				return err
			}
		case codes.OK:
			id, err := owner.DataAt("userId")
			if err != nil {
				return err
			}
			if id != actor {
				return domain.ErrProfileConflict
			}
		default:
			return err
		}
		stored := profileDocument{DisplayName: next.DisplayName, Handle: next.Handle, Bio: next.Bio, Visible: next.Visible, Revision: next.Revision}
		if err := tx.Update(ref, []firestore.Update{{Path: "profile", Value: stored}}); err != nil {
			return err
		}
		return tx.Create(ref.Collection("profileRevisions").Doc(fmt.Sprint(next.Revision)), map[string]any{"profile": stored, "changedAt": firestore.ServerTimestamp})
	})
}

// VisibleProfileAccount resolves a current handle or retained alias for a signed-in reader.
func (a Accounts) VisibleProfileAccount(tx *firestore.Transaction, reader, handle string) (string, error) {
	id, _, err := a.visibleProfile(tx, reader, handle)
	if errors.Is(err, domain.ErrProfileNotFound) || errors.Is(err, domain.ErrInactiveAccount) {
		return "", nil
	}
	return id, err
}

func (a Accounts) accountProfile(tx *firestore.Transaction, actor string) (accountProfile, error) {
	var user accountProfile
	if !domain.ValidUserID(actor) {
		return user, domain.ErrInactiveAccount
	}
	doc, err := tx.Get(a.Client.Collection("users").Doc(actor))
	if status.Code(err) == codes.NotFound {
		return user, domain.ErrInactiveAccount
	}
	if err != nil {
		return user, err
	}
	if err = doc.DataTo(&user); err != nil {
		return user, err
	}
	if user.State != "active" {
		return user, domain.ErrInactiveAccount
	}
	return user, nil
}

func (a Accounts) OwnProfile(ctx context.Context, actor string) (p domain.Profile, err error) {
	err = a.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		user, err := a.accountProfile(tx, actor)
		if err != nil {
			return err
		}
		p = user.Profile.profile()
		return nil
	}, firestore.ReadOnly)
	return
}

func (a Accounts) PublicProfile(ctx context.Context, reader, handle string) (p domain.Profile, err error) {
	err = a.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		var e error
		_, p, e = a.visibleProfile(tx, reader, handle)
		return e
	}, firestore.ReadOnly)
	return
}

func (a Accounts) visibleProfile(tx *firestore.Transaction, reader, handle string) (string, domain.Profile, error) {
	var empty domain.Profile
	if !domain.ValidHandle(handle) {
		return "", empty, domain.ErrProfileNotFound
	}
	if _, err := a.accountProfile(tx, reader); err != nil {
		return "", empty, err
	}
	key, err := tx.Get(a.Client.Collection("profileHandles").Doc(handle))
	if status.Code(err) == codes.NotFound {
		return "", empty, domain.ErrProfileNotFound
	}
	if err != nil {
		return "", empty, err
	}
	var index struct {
		UserID string `firestore:"userId"`
	}
	if err := key.DataTo(&index); err != nil {
		return "", empty, err
	}
	user, err := a.accountProfile(tx, index.UserID)
	if errors.Is(err, domain.ErrInactiveAccount) {
		return "", empty, domain.ErrProfileNotFound
	}
	if err != nil {
		return "", empty, err
	}
	profile := user.Profile.profile()
	if profile.Byline(true, true) == nil {
		return "", empty, domain.ErrProfileNotFound
	}
	return index.UserID, profile, nil
}

type preferenceDocument struct {
	Locale   string `firestore:"locale"`
	TimeZone string `firestore:"timeZone"`
	Revision int64  `firestore:"revision"`
}

func (a Accounts) Preferences(ctx context.Context, actor string) (domain.Preferences, error) {
	var p domain.Preferences
	err := a.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		user, err := a.accountProfile(tx, actor)
		if err != nil {
			return err
		}
		p = user.preferences()
		return nil
	}, firestore.ReadOnly)
	return p, err
}

func (user accountProfile) preferences() domain.Preferences {
	if user.Preferences == nil {
		return domain.DefaultPreferences()
	}
	return domain.Preferences(*user.Preferences)
}

func (a Accounts) UpdatePreferences(ctx context.Context, actor string, version int64, locale, zone *string) (p domain.Preferences, err error) {
	err = a.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		user, err := a.accountProfile(tx, actor)
		if err != nil {
			return err
		}
		current := user.preferences()
		p, err = current.Update(locale, zone)
		if err != nil {
			return err
		}
		if current.Revision != version {
			return domain.ErrProfileConflict
		}
		if p == current {
			return nil
		}
		p.Revision++
		return tx.Update(a.Client.Collection("users").Doc(actor), []firestore.Update{{Path: "preferences", Value: preferenceDocument(p)}})
	})
	return
}
