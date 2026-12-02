package firestore

import (
	"errors"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"os"
	"testing"

	"cloud.google.com/go/firestore"
	identitydomain "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/domain"
	"github.com/google/uuid"
)

func TestResolveOrCreate(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "identity-accounts-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	accounts := Accounts{client}
	external := identitydomain.ExternalIdentity{Issuer: "line", Provider: "one", Subject: uuid.NewString()}
	type result struct {
		id  identitydomain.UserID
		err error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() { id, err := accounts.ResolveOrCreate(ctx, external); results <- result{id, err} }()
	}
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.id == "" || first.id != second.id || string(first.id) == external.Subject {
		t.Fatalf("concurrent resolution: %+v %+v", first, second)
	}
	subject, err := accounts.ExternalSubject(ctx, first.id, external.Issuer, external.Provider)
	if err != nil || subject != external.Subject {
		t.Fatalf("reverse binding: %q %v", subject, err)
	}
	if _, err := accounts.ExternalSubject(ctx, first.id, external.Issuer, "two"); !errors.Is(err, identitydomain.ErrInvalidIdentity) {
		t.Fatalf("unexpected provider: %v", err)
	}
	other := external
	other.Provider = "two"
	id, err := accounts.ResolveOrCreate(ctx, other)
	if err != nil || id == first.id {
		t.Fatalf("other scope: %s %v", id, err)
	}
	_, err = client.Collection("users").Doc(string(first.id)).Update(ctx, []firestore.Update{{Path: "state", Value: "disabled"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.ResolveOrCreate(ctx, external); !errors.Is(err, identitydomain.ErrInactiveAccount) {
		t.Fatalf("inactive account: %v", err)
	}
	nonAccount := "00000000-0000-0000-0000-000000000000"
	if _, err := accounts.ExternalSubject(ctx, identitydomain.UserID(nonAccount), external.Issuer, external.Provider); !errors.Is(err, identitydomain.ErrInvalidIdentity) {
		t.Fatalf("invalid platform account: %v", err)
	}
	ref := client.Collection("externalIdentities").Doc(firestorekey.Encode(other.Issuer, other.Provider, other.Subject))
	if _, err := client.Collection("users").Doc(nonAccount).Set(ctx, map[string]string{"state": "active"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ref.Update(ctx, []firestore.Update{{Path: "userId", Value: nonAccount}}); err != nil {
		t.Fatal(err)
	}
	if id, err := accounts.ResolveOrCreate(ctx, other); err == nil || id != "" {
		t.Fatalf("malformed binding authenticated: %q %v", id, err)
	}

}
