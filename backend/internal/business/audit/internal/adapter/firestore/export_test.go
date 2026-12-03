package auditdb

import (
	"errors"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/audit"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestEmulatorControlledExportRetention(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-export-retention")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	root := db.Collection("channels").NewDoc()
	scope := audit.Scope{Kind: "organization", ID: "org"}
	base := root.Collection("organizations").Doc(scope.ID)
	actor := "owner"
	const exportID = "00000000-0000-4000-8000-000000000001"
	store := Store{DB: db, Channel: root.ID, Authorize: func(_ *firestore.Transaction, _ *firestore.DocumentRef, _ audit.Scope, a string) (bool, error) {
		return a == actor, nil
	}}
	set := func(ref *firestore.DocumentRef, v any) {
		t.Helper()
		if _, err := ref.Set(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	f := audit.Filter{From: now.Add(-time.Hour), Until: now.Add(-time.Minute)}
	run := func(actor string, filter *audit.Filter, want error) {
		t.Helper()
		result, err := store.Export(ctx, actor, scope, exportID, filter)
		if !errors.Is(err, want) {
			t.Fatalf("export: %v, want %v", err, want)
		}
		if err == nil && (result.Export.Count != 1 || len(result.Events) != 1) {
			t.Fatal(result)
		}
	}
	run(actor, &f, audit.ErrExportPolicy)
	p := exportPolicy{Revision: 1, DataClass: "governance-audit", ApprovedBy: "reviewer", LegalBasis: "test", Exporters: []string{actor}, DownloadSeconds: 60, RetentionSeconds: 120}
	policy := base.Collection("auditPolicies").Doc("export")
	set(policy, p)
	row := root.Collection("membershipAudits").Doc("receipt")
	set(row, map[string]any{"resourceType": "organization", "resourceId": scope.ID, "actorUserId": "member", "action": "accept_invitation", "at": now.Add(-10 * time.Minute)})
	run("other", &f, audit.ErrNotFound)
	run(actor, &f, nil)
	run(actor, &f, nil)
	run(actor, nil, nil)
	p.Revision++
	set(policy, p)
	run(actor, nil, audit.ErrNotFound)
	p.Revision--
	set(policy, p)
	ref := base.Collection("auditExports").Doc(exportID)
	doc, err := ref.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var rec snapshot
	if err := doc.DataTo(&rec); err != nil {
		t.Fatal(err)
	}
	rec.Watermark = now.Add(-3 * time.Minute)
	rec.ExpiresAt = now.Add(-time.Minute)
	rec.DeleteAfter = now.Add(-time.Second)
	set(ref, rec)
	hold := base.Collection("auditExportHolds").Doc(exportID)
	set(hold, map[string]any{"approvedBy": "custodian", "basis": "test"})
	if err := PurgeExport(ctx, db, base, exportID); !errors.Is(err, audit.ErrExportPolicy) {
		t.Fatalf("incomplete hold: %v", err)
	}
	if _, err := ref.Get(ctx); err != nil {
		t.Fatal(err)
	}
	set(hold, map[string]any{"approvedBy": "custodian", "basis": "test", "releaseCondition": "proceeding closed"})
	run(actor, nil, audit.ErrNotFound)
	purge := func() {
		t.Helper()
		if err := PurgeExport(ctx, db, base, exportID); err != nil {
			t.Fatal(err)
		}
	}
	purge()
	if _, err := ref.Get(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := hold.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	purge()
	if _, err := ref.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
	// A restored snapshot with a different watermark requires review.
	foreign := rec
	foreign.Watermark = rec.Watermark.Add(time.Second)
	set(ref, foreign)
	if err := PurgeExport(ctx, db, base, exportID); !errors.Is(err, audit.ErrExportPolicy) {
		t.Fatalf("ambiguous deletion receipt: %v", err)
	}
	if _, err := ref.Get(ctx); err != nil {
		t.Fatal(err)
	}
	set(ref, rec)
	run(actor, &f, audit.ErrNotFound)
	purge()
	if _, err := ref.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
	if _, err := row.Get(ctx); err != nil {
		t.Fatal(err)
	}
}
