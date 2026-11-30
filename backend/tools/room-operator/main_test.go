package main

import (
	"cloud.google.com/go/firestore"
	"github.com/google/uuid"
	"os"
	"testing"
	"time"
)

func TestNominationReplayAndRevision(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-room-operator")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ref := db.Collection("channels").Doc(uuid.NewString()).Collection("lineGroupSetupOperators").Doc("test")
	c := change{action: "nominate", user: "operator", expected: "none", ticket: "ticket", request: uuid.NewString()}
	if err := apply(ctx, db, ref, c); err != nil {
		t.Fatal(err)
	}
	snap, err := ref.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	revoke := change{action: "revoke", expected: snap.UpdateTime.UTC().Format(time.RFC3339Nano), ticket: "departure", request: uuid.NewString()}
	if err := apply(ctx, db, ref, revoke); err != nil {
		t.Fatal(err)
	}
	if err := apply(ctx, db, ref, c); err != nil {
		t.Fatal(err)
	}
	revoke.request = uuid.NewString()
	if err := apply(ctx, db, ref, revoke); err == nil {
		t.Fatal("stale revision accepted")
	}
}
