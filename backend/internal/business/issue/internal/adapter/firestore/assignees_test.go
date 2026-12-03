package firestore

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	db "cloud.google.com/go/firestore"
	history "github.com/963sup/line-mini-app-bot/internal/business/change"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	issueport "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/application/port"
)

func TestAssigneeSchemaRequiresCanonicalArrays(t *testing.T) {
	endpoint := os.Getenv("FIRESTORE_EMULATOR_HOST")
	if endpoint == "" {
		t.Skip("requires Firestore emulator")
	}
	host, _, err := net.SplitHostPort(endpoint)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		t.Fatal("requires loopback emulator")
	}
	ctx := t.Context()
	client, err := db.NewClient(ctx, "issue-assignees-local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	parent := client.Collection("channels").NewDoc().Collection("repositories").Doc(strings.Repeat("a", 32))
	doc := parent.Collection("issues").Doc(strings.Repeat("1", 32))
	actor := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	now := time.Now().UTC().Truncate(time.Microsecond)
	model := issue.Issue{ID: doc.ID, RepositoryID: parent.ID, Number: 1, Version: 1, Title: "Schema", State: "open", CreatorID: actor, CreatedAt: now, UpdatedAt: now}
	if _, err := doc.Set(ctx, encode(model)); err != nil {
		t.Fatal(err)
	}
	read := func() (issue.Issue, error) { snap, err := doc.Get(ctx); return decode(snap, err, parent.ID) }
	got, err := read()
	if err != nil || got.AssigneeIDs == nil || len(got.AssigneeIDs) != 0 {
		t.Fatalf("canonical empty array: %+v, %v", got, err)
	}
	for _, value := range []any{db.Delete, nil, []string{}, []string{actor}, []string{actor, actor}} {
		if _, err := doc.Update(ctx, []db.Update{{Path: "assigneeId", Value: actor}, {Path: "assigneeIds", Value: value}}); err != nil {
			t.Fatal(err)
		}
		if _, err := read(); !errors.Is(err, issueport.ErrUnavailable) {
			t.Fatalf("invalid stored assignment accepted: %v", err)
		}
	}
	if _, err := doc.Set(ctx, encode(model)); err != nil {
		t.Fatal(err)
	}
	changeDoc := doc.Collection("changes").Doc("1")
	revision := change{AssigneeIDs: []string{}, PriorAssigneeIDs: []string{}, ActorID: actor, To: "open", At: now, Version: 1}
	if _, err := changeDoc.Set(ctx, revision); err != nil {
		t.Fatal(err)
	}
	readRevision := func() error {
		return client.RunTransaction(ctx, func(_ context.Context, tx *db.Transaction) error {
			_, err := Versions(tx, parent, doc.ID, [2]int64{1, 1})
			return err
		}, db.ReadOnly)
	}
	if err := readRevision(); err != nil {
		t.Fatal(err)
	}
	if _, err := changeDoc.Update(ctx, []db.Update{{Path: "priorAssigneeIds", Value: db.Delete}}); err != nil {
		t.Fatal(err)
	}
	if err := readRevision(); !errors.Is(err, history.ErrNotFound) {
		t.Fatalf("incomplete historical assignment accepted: %v", err)
	}
}
