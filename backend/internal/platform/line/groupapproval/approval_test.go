package groupapproval

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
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
	defer db.Close()
	s := Store{DB: db, Channel: uuid.NewString()}
	root := db.Collection("channels").Doc(s.Channel)
	group := "C" + strings.Repeat("a", 32)
	operator := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	actor := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	target := uuid.NewString()
	key := uuid.NewString()
	grant := grantRef(root, group)
	if _, err := grant.Set(ctx, map[string]any{"userId": operator}); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, group, key, actor, "team", target, "request"); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, group, key, operator, "team", uuid.NewString(), "approve"); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if err := s.Record(ctx, group, key, operator, "team", target, "approve"); err != nil {
		t.Fatal(err)
	}
	check := func(kind, id string, updated time.Time, want error) {
		t.Helper()
		err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			signer, err := Signer(tx, root, group, key, actor, kind, id, updated)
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
	check("repository", target, time.Time{}, ErrDenied)
	check("team", uuid.NewString(), time.Time{}, ErrDenied)
	check("team", target, time.Now().Add(time.Minute), ErrConflict)
	if _, err := grant.Collection("bindingRequests").Doc(key).Update(ctx, []firestore.Update{{Path: "created", Value: time.Now().Add(-25 * time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	check("team", target, time.Time{}, ErrConflict)
}
