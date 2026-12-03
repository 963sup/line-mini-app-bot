package firestore

import (
	"context"
	"errors"
	"os"
	"testing"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/internal/domain"
	"github.com/google/uuid"
)

func TestProfileConsentRenameAndHistoricalByline(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "profile-consent-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	a := Accounts{db}
	account := func() string {
		id, err := a.ResolveOrCreate(ctx, domain.ExternalIdentity{Issuer: "line", Provider: "test", Subject: uuid.NewString()})
		if err != nil {
			t.Fatal(err)
		}
		return string(id)
	}
	author, reader := account(), account()
	handle := "p-" + uuid.NewString()
	p := domain.Profile{Attribution: domain.Attribution{DisplayName: "Initial", Handle: handle}}
	if err := a.UpdateProfile(ctx, author, 0, p); err != nil {
		t.Fatal(err)
	}
	check := func(viewer, alias string, visible bool) {
		t.Helper()
		err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			id, err := a.VisibleProfileAccount(tx, viewer, alias)
			if err != nil {
				return err
			}
			b, err := a.Byline(tx, viewer, author)
			if err != nil {
				return err
			}
			if visible {
				if id != author || b == nil || *b != p.Attribution {
					t.Errorf("unexpected projection: id=%q byline=%+v", id, b)
				}
			} else if id != "" || b != nil {
				t.Errorf("private data: %q %+v", id, b)
			}
			return nil
		}, firestore.ReadOnly)
		if err != nil {
			t.Fatal(err)
		}
	}
	check(reader, handle, false)
	p.Visible = true
	if err := a.UpdateProfile(ctx, author, 1, p); err != nil {
		t.Fatal(err)
	}
	check(reader, handle, true)
	check("", handle, false)
	p.DisplayName = "Current"
	p.Handle = "p-" + uuid.NewString()
	if err := a.UpdateProfile(ctx, author, 2, p); err != nil {
		t.Fatal(err)
	}
	check(reader, handle, true)
	check(reader, p.Handle, true)
	previous := p
	previous.Handle = handle
	if err := a.UpdateProfile(ctx, reader, 0, previous); !errors.Is(err, domain.ErrProfileConflict) {
		t.Fatalf("alias takeover: %v", err)
	}
	if err := a.UpdateProfile(ctx, author, 1, previous); !errors.Is(err, domain.ErrProfileConflict) {
		t.Fatalf("stale update: %v", err)
	}
	p.Visible = false
	if err := a.UpdateProfile(ctx, author, 3, p); err != nil {
		t.Fatal(err)
	}
	check(reader, handle, false)
	p.Visible = true
	if err := a.UpdateProfile(ctx, author, 4, p); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("users").Doc(author).Update(ctx, []firestore.Update{{Path: "state", Value: "disabled"}}); err != nil {
		t.Fatal(err)
	}
	check(reader, handle, false)
	if err := a.UpdateProfile(ctx, author, 5, p); !errors.Is(err, domain.ErrInactiveAccount) {
		t.Fatalf("disabled author modified profile: %v", err)
	}
}
