package auditdb

import (
	"errors"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/audit"
)

func TestEmulatorOwnerScopedReceiptPage(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-audit-query")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	root := db.Collection("channels").NewDoc()
	org := root.Collection("organizations").NewDoc()
	viewer := "current-owner"
	if _, err := org.Set(ctx, map[string]any{"allowed": viewer}); err != nil {
		t.Fatal(err)
	}
	store := Store{DB: db, Channel: root.ID, Authorize: func(tx *firestore.Transaction, root *firestore.DocumentRef, scope audit.Scope, actor string) (bool, error) {
		d, err := tx.Get(root.Collection("organizations").Doc(scope.ID))
		if err != nil {
			return false, err
		}
		return d.Data()["allowed"] == actor, nil
	}}
	now := time.Now().UTC().Add(-time.Minute)
	for _, r := range []struct {
		org, doc string
		at       time.Time
	}{
		{org.ID, "sensitive-invitation", now}, {org.ID, "another-secret", now}, {"foreign", "private", now}, {org.ID, "expired", now.Add(-audit.OnlineWindow)},
	} {
		_, err := root.Collection("membershipAudits").Doc(r.doc).Set(ctx, map[string]any{"resourceType": "organization", "resourceId": r.org, "actorUserId": "alice", "action": "accept_invitation", "at": r.at})
		if err != nil {
			t.Fatal(err)
		}
	}
	scope := audit.Scope{Kind: "organization", ID: org.ID}
	filter := audit.Filter{Limit: 1}
	page, err := store.List(ctx, viewer, scope, filter, nil)
	if err != nil || len(page.Events) != 1 || page.Next == nil || len(page.Next.ID) != 64 {
		t.Fatal(page, err)
	}
	page, err = store.List(ctx, viewer, scope, filter, page.Next)
	if err != nil || len(page.Events) != 1 || page.Next != nil {
		t.Fatal(page, err)
	}
	if _, err := org.Update(ctx, []firestore.Update{{Path: "allowed", Value: "new-owner"}}); err != nil {
		t.Fatal(err)
	}
	if leaked, err := store.List(ctx, viewer, scope, filter, nil); !errors.Is(err, audit.ErrNotFound) || leaked != nil {
		t.Fatal(leaked, err)
	}
}

func TestEmulatorRepositoryReceiptsRequireBothOwnershipFacts(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-audit-repository-scope")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	root := db.Collection("channels").NewDoc()
	scope := audit.Scope{Kind: "organization", ID: "current-org"}
	store := Store{DB: db, Channel: root.ID, Authorize: func(*firestore.Transaction, *firestore.DocumentRef, audit.Scope, string) (bool, error) {
		return true, nil
	}}
	set := func(ref *firestore.DocumentRef, fields map[string]any) {
		t.Helper()
		if _, err := ref.Set(ctx, fields); err != nil {
			t.Fatal(err)
		}
	}
	owned := root.Collection("repositories").Doc("current")
	other := root.Collection("repositories").Doc("foreign")
	store.Repositories = func(tx *firestore.Transaction, _ *firestore.DocumentRef, ownerID string) ([]*firestore.DocumentRef, error) {
		repository, err := tx.Get(owned)
		if err != nil || repository.Data()["ownerId"] != ownerID {
			return nil, err
		}
		return []*firestore.DocumentRef{owned}, nil
	}
	set(owned, map[string]any{"ownerType": "ORGANIZATION", "ownerId": scope.ID})
	set(other, map[string]any{"ownerType": "ORGANIZATION", "ownerId": "other-org"})
	for _, ref := range []*firestore.DocumentRef{owned, other} {
		for _, original := range []string{scope.ID, "other-org"} {
			set(ref.Collection("collaborationAudits").Doc(original), map[string]any{
				"scopeType": "organization", "scopeId": original, "repositoryId": ref.ID, "actorId": "owner",
				"change":     map[string]any{"action": "change_role", "requestId": "request-1", "role": "admin", "targetUserId": "sensitive-target"},
				"beforeRole": "read", "committedAt": firestore.ServerTimestamp,
			})
		}
	}
	page, err := store.List(ctx, "owner", scope, audit.Filter{Action: "change_role", RequestID: "request-1", Limit: 10}, nil)
	if err != nil || len(page.Events) != 1 {
		t.Fatal(page, err)
	}
	event := page.Events[0]
	if event.Resource != owned.ID || event.ScopeID != scope.ID || event.PreviousRole != "read" || event.Role != "admin" {
		t.Fatal(event)
	}
	for _, change := range []struct{ action, before, after string }{{"archived", "ACTIVE", "ARCHIVED"}, {"unarchived", "ARCHIVED", "ACTIVE"}, {"deleted", "ACTIVE", "DELETED"}, {"restored", "DELETED", "ACTIVE"}} {
		for _, org := range []string{scope.ID, "foreign"} {
			set(owned.Collection("changes").Doc(change.action+org), map[string]any{"action": change.action, "repositoryId": owned.ID, "ownerType": "ORGANIZATION", "ownerId": org, "actorUserId": "owner", "version": int64(4), "previousStatus": change.before, "status": change.after, "at": firestore.ServerTimestamp})
		}
		page, err := store.List(ctx, "owner", scope, audit.Filter{Action: change.action, Limit: 10}, nil)
		if err != nil || len(page.Events) != 1 {
			t.Fatalf("%s page: %+v %v", change.action, page, err)
		}
		event := page.Events[0]
		if event.PreviousStatus != change.before || event.Status != change.after || event.Revision != 4 {
			t.Fatalf("incomplete lifecycle receipt: %+v", event)
		}
	}
	if _, err := owned.Update(ctx, []firestore.Update{{Path: "ownerId", Value: "new-owner"}}); err != nil {
		t.Fatal(err)
	}
	after, err := store.List(ctx, "owner", scope, audit.Filter{Limit: 10}, nil)
	if err != nil || len(after.Events) != 0 {
		t.Fatal(after, err)
	}
}
