package authorizationdb

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
	"github.com/google/uuid"
)

func TestDelegatedConsentScopeExpiryAndResourceChanges(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-group-consent")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	s := Store{DB: db, Channel: uuid.NewString()}
	root := db.Collection("channels").Doc(s.Channel)
	group := "C" + strings.Repeat("a", 32)
	operator := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	actor := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	target := uuid.NewString()
	key := uuid.NewString()
	binding := authorizationdomain.Binding{Group: group, Request: key, Actor: actor, Kind: "team", Target: target}
	grant := grantRef(root, group)
	if _, err := grant.Set(ctx, map[string]any{"userId": operator}); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, binding, "request"); err != nil {
		t.Fatal(err)
	}
	binding.Actor = operator
	binding.Target = uuid.NewString()
	if err := s.Record(ctx, binding, "approve"); !errors.Is(err, authorizationdomain.ErrConflict) {
		t.Fatal(err)
	}
	binding.Target = target
	if err := s.Record(ctx, binding, "approve"); err != nil {
		t.Fatal(err)
	}
	check := func(kind, id string, updated time.Time, want error) {
		t.Helper()
		err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			signer, err := bindingSigner(tx, root, authorizationdomain.Binding{Group: group, Request: key, Actor: actor, Kind: kind, Target: id}, updated)
			if err == nil && signer != operator {
				t.Fatalf("unexpected signer %s", signer)
			}
			return err
		})
		if !errors.Is(err, want) {
			t.Fatalf("got %v, want %v", err, want)
		}
	}
	check("team", target, time.Time{}, nil)
	check("repository", target, time.Time{}, authorizationdomain.ErrDenied)
	check("team", uuid.NewString(), time.Time{}, authorizationdomain.ErrDenied)
	check("team", target, time.Now().Add(time.Minute), authorizationdomain.ErrConflict)
	if _, err := grant.Collection("bindingRequests").Doc(key).Update(ctx, []firestore.Update{{Path: "created", Value: time.Now().Add(-25 * time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	check("team", target, time.Time{}, authorizationdomain.ErrConflict)
}
