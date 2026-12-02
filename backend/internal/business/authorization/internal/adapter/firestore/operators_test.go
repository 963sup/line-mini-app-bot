package authorizationdb

import (
	"os"
	"testing"

	"cloud.google.com/go/firestore"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization/internal/domain"
	"github.com/google/uuid"
)

func TestNominationReplayAndRevision(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-group-binding-admin")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	store := Store{DB: db, Channel: uuid.NewString()}
	group := "Caaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	c := authorizationdomain.OperatorChange{Action: "nominate", User: uuid.NewString(), Expected: "none", Ticket: "ticket", Request: uuid.NewString()}
	if err := store.ChangeOperator(ctx, group, c); err != nil {
		t.Fatal(err)
	}
	revision, _, err := store.InspectOperator(ctx, group)
	if err != nil {
		t.Fatal(err)
	}
	revoke := authorizationdomain.OperatorChange{Action: "revoke", Expected: revision, Ticket: "departure", Request: uuid.NewString()}
	if err := store.ChangeOperator(ctx, group, revoke); err != nil {
		t.Fatal(err)
	}
	if err := store.ChangeOperator(ctx, group, c); err != nil {
		t.Fatal(err)
	}
	revoke.Request = uuid.NewString()
	if err := store.ChangeOperator(ctx, group, revoke); err == nil {
		t.Fatal("stale revision accepted")
	}
}
