package firestore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	accountfixture "github.com/963sup/line-mini-app-bot/internal/bootstrap/testfixture"
	membershiptest "github.com/963sup/line-mini-app-bot/internal/business/internal/testfixture"
	"github.com/963sup/line-mini-app-bot/internal/business/journal"
	journalquery "github.com/963sup/line-mini-app-bot/internal/business/journal/internal/application/query"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	objectcomposition "github.com/963sup/line-mini-app-bot/internal/business/object/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	projectcomposition "github.com/963sup/line-mini-app-bot/internal/business/project/composition"

	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const journalWriter = "12345678-aaaa-4aaa-8aaa-aaaaaaaaaaaa"

type testGroupCatalog string

func (g testGroupCatalog) VisibleGroup(_ context.Context, actor, id string) (bool, error) {
	return actor == journalWriter && id == string(g), nil
}

func (g testGroupCatalog) VisibleGroupIDs(_ context.Context, actor, _ string) ([]string, string, error) {
	if actor != journalWriter {
		return nil, "", nil
	}
	return []string{string(g)}, "", nil
}

func TestPublishingAndScopedPagination(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	client, e := firestore.NewClient(ctx, "journal-local")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Firestore client: %v", err)
		}
	})
	channel := fmt.Sprintf("test-%d", time.Now().UnixNano())
	g := "C" + strings.Repeat("a", 32)
	store := Store{ObjectName: objectcomposition.ReferenceName, SpaceName: repocomposition.SpaceReferenceName, Client: client, Channel: channel, ReferenceCatalog: journalquery.ReferenceCatalog{Groups: testGroupCatalog(g)}}
	rid := strings.Repeat("b", 32)
	repo := client.Collection("channels").Doc(channel).Collection("repositories").Doc(rid)
	owner := "11111111-1111-4111-8111-111111111111"
	_, e = repo.Set(ctx, map[string]any{"id": rid, "slug": "fixture-" + rid, "visibility": "private", "ownerType": "ORGANIZATION", "ownerId": owner, "groupId": g, "status": "ACTIVE", "version": int64(1)})
	if e != nil {
		t.Fatal(e)
	}
	activeAccount := accountfixture.ActiveAccounts(t, client, journalWriter)
	members := membershipdb.New(client, channel, membershipdb.ResourceReaders{ActiveAccount: activeAccount, OrganizationScope: orgcomposition.MembershipScope})
	organizations := orgcomposition.New(client, channel, orgcomposition.Dependencies{OrganizationMember: members.OrganizationMember, ActiveAccount: activeAccount, OpenOrganization: membershipdb.OpenOrganization, ParentIDs: membershipdb.ParentIDs})
	if _, err := membershiptest.Organization(ctx, client.Collection("channels").Doc(channel).Collection("organizations").Doc(owner), journalWriter); err != nil {
		t.Fatal(err)
	}
	repoStore := repocomposition.New(client, channel, repocomposition.Dependencies{FormalOwners: organizations.FormalOwners})
	repositories := repoStore
	store.AllowsRepository = repoStore.AllowsRepository
	store.LookupRepository = repositories.LookupVisibleReference
	draft := journal.Draft{RepositoryID: rid, WorkDate: time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC), Today: []journal.Work{{Name: "鋪設", Percent: 40}}}
	entry, e := store.Create(ctx, journalWriter, "key", draft)
	if e != nil {
		t.Fatal(e)
	}
	replay, e := store.Create(ctx, journalWriter, "key", draft)
	if e != nil || replay.ID != entry.ID || !entry.CreatedAt.Equal(replay.CreatedAt) {
		t.Fatalf("replay: %v", e)
	}
	draft.Today[0].Percent = 41
	if _, e := store.Create(ctx, journalWriter, "key", draft); !errors.Is(e, journal.ErrConflict) {
		t.Fatalf("expected conflict: %v", e)
	}
	if _, e := store.Get(ctx, "outsider", entry.ID); !errors.Is(e, journal.ErrNotFound) {
		t.Fatalf("unauthorized detail: %v", e)
	}
	if _, e := store.Create(ctx, "outsider", "other", draft); !errors.Is(e, journal.ErrNotFound) {
		t.Fatalf("unauthorized write: %v", e)
	}
	for i := 0; i < 20; i++ {
		if _, e := store.Create(ctx, journalWriter, fmt.Sprint(i), draft); e != nil {
			t.Fatal(e)
		}
	}
	f := journal.Filter{RepositoryID: rid, WorkDate: "2026-11-18"}
	p, e := store.List(ctx, journalWriter, f)
	if e != nil || len(p.Items) != 20 || p.NextCursor == "" {
		t.Fatalf("page: %d %v", len(p.Items), e)
	}
	f.Cursor = p.NextCursor
	p, e = store.List(ctx, journalWriter, f)
	if e != nil || len(p.Items) != 1 || p.Items[0].ID != entry.ID {
		t.Fatalf("continuation: %d %v", len(p.Items), e)
	}
	f.GroupID = g
	if _, e := store.List(ctx, journalWriter, f); !errors.Is(e, journal.ErrInput) {
		t.Fatalf("filter changed: %v", e)
	}

	// A linked repository can become unavailable while the publishing group remains readable.
	projects := projectcomposition.New(client, channel, projectcomposition.Dependencies{
		Access:              projectcomposition.AccessReaders{ActiveAccount: activeAccount, OrganizationOwners: organizations.FormalOwners, MemberGeneration: members.OrganizationMemberGeneration},
		OrganizationVisible: organizations.VisibleTo, LookupRepository: repositories.LookupVisibleReference,
	})
	store.LookupVisibleProjectOwnerID = projects.LookupVisibleOwnerID
	store.CheckProject = projects.CheckReference
	t.Run("project reference must remain visible at commit and replay", func(t *testing.T) {
		projectID, err := projects.Create(ctx, journalWriter, "organization", owner, "journal-project-reference", "工地")
		if err != nil {
			t.Fatal(err)
		}
		publisher := store
		projectDraft := draft
		projectDraft.Today = []journal.Work{{Name: "現場", Reference: &journal.Reference{Kind: "project", ID: projectID}}}
		published, err := publisher.Create(ctx, journalWriter, "visible-project", projectDraft)
		if err != nil {
			t.Fatal(err)
		}
		// Preserve the successful lookup but remove the source before either commit.
		publisher.LookupVisibleProjectOwnerID = func(context.Context, string, string, string, string) (string, error) { return owner, nil }
		if _, err := store.root().Collection("organizations").Doc(owner).Collection("projects").Doc(projectID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		entries := store.repositoryEntries(rid)
		receipts := store.root().Collection("journalReceipts")
		for _, key := range []string{"visible-project", "missing-project"} {
			id := firestorekey.Digest([]byte(journalWriter + "\x00" + key))[:32]
			if _, err := publisher.Create(ctx, journalWriter, key, projectDraft); !errors.Is(err, journal.ErrNotFound) {
				t.Fatal("reference outlived project", err)
			}
			for _, ref := range []*firestore.DocumentRef{entries.Doc(id), receipts.Doc(id)} {
				row, err := ref.Get(ctx)
				if id == published.ID {
					if err != nil || !row.UpdateTime.Equal(row.CreateTime) {
						t.Fatal("replay changed document", err)
					}
				} else if status.Code(err) != codes.NotFound {
					t.Fatal("denial left document", err)
				}
			}
		}
	})
	draft.Today[0].Reference = &journal.Reference{Kind: "repository", ID: rid}
	objectID, childID, spaceID := strings.Repeat("c", 32), strings.Repeat("d", 32), strings.Repeat("e", 32)
	object := repo.Collection("objects").Doc(objectID)
	child := repo.Collection("objects").Doc(childID)
	space := repo.Collection("spaces").Doc(spaceID)
	for ref, data := range map[*firestore.DocumentRef]map[string]any{
		object: {"schemaVersion": 2, "id": objectID, "repositoryId": rid, "name": "父物件"},
		child:  {"schemaVersion": 2, "id": childID, "repositoryId": rid, "parentId": objectID, "name": "子物件"},
		space:  {"id": spaceID, "repositoryId": rid, "name": "作業空間"},
	} {
		if _, e := ref.Set(ctx, data); e != nil {
			t.Fatal(e)
		}
	}
	draft.Today[0].ObjectID, draft.Today[0].SpaceIDs = childID, []string{spaceID}
	draft.Tomorrow = []journal.Work{{Name: "明日工作", Percent: 60, Reference: &journal.Reference{Kind: "repository", ID: rid}, ObjectID: objectID, SpaceIDs: []string{spaceID}}}
	linked, e := store.Create(ctx, journalWriter, "linked", draft)
	if e != nil {
		t.Fatal(e)
	}
	assertSnapshot := func(entry journal.Entry) {
		t.Helper()
		if len(entry.Today) != 1 || len(entry.Tomorrow) != 1 {
			t.Fatalf("missing work rows: %+v", entry)
		}
		row := entry.Today[0]
		if row.ObjectID != childID || row.ObjectName != "子物件" || len(row.SpaceIDs) != 1 || row.SpaceIDs[0] != spaceID || len(row.SpaceNames) != 1 || row.SpaceNames[0] != "作業空間" {
			t.Fatalf("wrong today snapshot: %+v", row)
		}
		if row := entry.Tomorrow[0]; row.ObjectName != "父物件" || len(row.SpaceNames) != 1 || row.SpaceNames[0] != "作業空間" {
			t.Fatalf("wrong tomorrow snapshot: %+v", row)
		}
	}
	assertSnapshot(linked)
	if draft.Today[0].ObjectName != "" || len(draft.Today[0].SpaceNames) != 0 || draft.Tomorrow[0].ObjectName != "" {
		t.Fatal("publishing mutated the caller's retry payload")
	}
	for _, ref := range []*firestore.DocumentRef{object, child, space} {
		if _, e := ref.Update(ctx, []firestore.Update{{Path: "name", Value: "已改名"}}); e != nil {
			t.Fatal(e)
		}
	}
	replayed, e := store.Create(ctx, journalWriter, "linked", draft)
	if e != nil || replayed.ID != linked.ID || !replayed.CreatedAt.Equal(linked.CreatedAt) {
		t.Fatalf("snapshot replay: %v", e)
	}
	assertSnapshot(replayed)
	persisted, e := store.Get(ctx, journalWriter, linked.ID)
	if e != nil {
		t.Fatal(e)
	}
	assertSnapshot(persisted)
	otherRepo := repo.Parent.Doc(strings.Repeat("2", 32))
	if _, e := otherRepo.Set(ctx, map[string]any{"id": otherRepo.ID, "ownerId": "C" + strings.Repeat("3", 32), "status": "ACTIVE", "version": int64(1)}); e != nil {
		t.Fatal(e)
	}
	entriesBefore, e := store.repositoryEntries(rid).Documents(ctx).GetAll()
	if e != nil {
		t.Fatal(e)
	}
	receiptsBefore, e := store.root().Collection("journalReceipts").Documents(ctx).GetAll()
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name string
		row  journal.Work
		want error
	}{
		{"wrong-group", journal.Work{Reference: &journal.Reference{Kind: "repository", ID: otherRepo.ID}, ObjectID: objectID}, journal.ErrNotFound},
		{"missing-object", journal.Work{Reference: &journal.Reference{Kind: "repository", ID: rid}, ObjectID: strings.Repeat("f", 32)}, journal.ErrNotFound},
		{"duplicate-spaces", journal.Work{Reference: &journal.Reference{Kind: "repository", ID: rid}, SpaceIDs: []string{spaceID, spaceID}}, journal.ErrInput},
		{"missing-space", journal.Work{Reference: &journal.Reference{Kind: "repository", ID: rid}, ObjectID: objectID, SpaceIDs: []string{strings.Repeat("4", 32)}}, journal.ErrNotFound},
	} {
		invalid := draft
		invalid.Today = []journal.Work{tc.row}
		if _, e := store.Create(ctx, journalWriter, tc.name, invalid); !errors.Is(e, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, e, tc.want)
		}
	}
	entriesAfter, e := store.repositoryEntries(rid).Documents(ctx).GetAll()
	if e != nil {
		t.Fatal(e)
	}
	receiptsAfter, e := store.root().Collection("journalReceipts").Documents(ctx).GetAll()
	if e != nil || len(entriesAfter) != len(entriesBefore) || len(receiptsAfter) != len(receiptsBefore) {
		t.Fatalf("rejected source left an entry or receipt: entries %d -> %d, receipts %d -> %d, err %v", len(entriesBefore), len(entriesAfter), len(receiptsBefore), len(receiptsAfter), e)
	}
	legacy := linked
	legacy.ID = strings.Repeat("9", 32)
	legacy.RepositoryID, legacy.GroupID = "", g
	payload, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.entries(g).Doc(legacy.ID).Set(ctx, record{Payload: string(payload), Order: "2026-11-18/legacy"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.root().Collection("journalReceipts").Doc(legacy.ID).Set(ctx, receipt{Group: g}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, journalWriter, "legacy-rejected", legacy.Draft); !errors.Is(err, journal.ErrInput) {
		t.Fatalf("legacy write accepted: %v", err)
	}
	store.AllowsGroup = func(_ *firestore.Transaction, _ *firestore.DocumentRef, actor, group string) (bool, error) {
		return actor == journalWriter && group == g, nil
	}
	page, err := store.List(ctx, journalWriter, journal.Filter{GroupID: g, WorkDate: "2026-11-18"})
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != legacy.ID {
		t.Fatalf("legacy list failed: %+v %v", page, err)
	}
	const reader = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	if err := repocomposition.SeedTestCollaboration(t, ctx, client, channel, rid, reader, "read"); err != nil {
		t.Fatal(err)
	}
	if value, err := store.Get(ctx, reader, entry.ID); err != nil || value.ID != entry.ID {
		t.Fatalf("read collaborator detail: %+v %v", value, err)
	}
	readerFilter := journal.Filter{RepositoryID: rid, WorkDate: "2026-11-18"}
	readerPage, err := store.List(ctx, reader, readerFilter)
	if err != nil || len(readerPage.Items) != 20 || readerPage.NextCursor == "" {
		t.Fatalf("read collaborator first page: %d %v", len(readerPage.Items), err)
	}
	readerFilter.Cursor = readerPage.NextCursor
	if page, err := store.List(ctx, reader, readerFilter); err != nil || len(page.Items) == 0 || page.Items[len(page.Items)-1].ID != entry.ID || page.NextCursor != "" {
		t.Fatalf("read collaborator continuation: %+v %v", page, err)
	}
	_, kind, visibleOwner, found, err := repositories.LookupVisibleReference(ctx, reader, rid)
	if err != nil || !found {
		t.Fatalf("expected visible reference: %v", err)
	}
	stale := store
	stale.LookupRepository = func(_ context.Context, _, id string) (string, string, string, bool, error) {
		return id, kind, visibleOwner, true, nil
	}
	if err := repocomposition.SeedTestCollaboration(t, ctx, client, channel, rid, reader, ""); err != nil {
		t.Fatal(err)
	}
	if value, err := stale.Get(ctx, reader, entry.ID); !errors.Is(err, journal.ErrNotFound) || value.ID != "" {
		t.Fatalf("stale detail: %+v %v", value, err)
	}
	if page, err := stale.List(ctx, reader, journal.Filter{RepositoryID: rid}); !errors.Is(err, journal.ErrNotFound) || len(page.Items) != 0 {
		t.Fatalf("stale repository listing: %+v %v", page, err)
	}
	if page, err := stale.List(ctx, reader, readerFilter); !errors.Is(err, journal.ErrNotFound) || len(page.Items) != 0 || page.NextCursor != "" {
		t.Fatalf("stale repository continuation: %+v %v", page, err)
	}
	_, e = repo.Update(ctx, []firestore.Update{{Path: "status", Value: "INACTIVE"}})
	if e != nil {
		t.Fatal(e)
	}
	if _, err := store.Get(ctx, journalWriter, linked.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Fatalf("inactive repository still readable: %v", err)
	}
	redacted, e := store.Get(ctx, journalWriter, legacy.ID)
	if e != nil || redacted.Today[0].Reference != nil {
		t.Fatalf("redaction: %v", e)
	}
	for _, row := range append(redacted.Today, redacted.Tomorrow...) {
		if row.Reference != nil || row.ObjectID != "" || len(row.SpaceIDs) != 0 || row.ObjectName != "" || len(row.SpaceNames) != 0 {
			t.Fatalf("unreadable source leaked selection or names: %+v", row)
		}
	}
	if _, e := store.Create(ctx, journalWriter, "denied-source", draft); !errors.Is(e, journal.ErrNotFound) {
		t.Fatalf("inactive source: %v", e)
	}
}

func TestReferenceRedactionCoversBothDays(t *testing.T) {
	ref := journal.Reference{Kind: "repository", ID: "hidden"}
	work := journal.Work{Name: "task", Reference: &ref, ObjectName: "private"}
	draft := journal.Draft{Today: []journal.Work{work}, Tomorrow: []journal.Work{work}}
	cache := map[journal.Reference]error{ref: journal.ErrNotFound}
	if err := (&Store{}).applyWorkReferenceChecks(t.Context(), "reader", "", draft.GroupID, draft, true, cache); err != nil {
		t.Fatal(err)
	}
	for _, row := range []journal.Work{draft.Today[0], draft.Tomorrow[0]} {
		if row.Reference != nil || row.ObjectName != "" || row.Name != "task" {
			t.Fatalf("unexpected redacted work: %+v", row)
		}
	}
}
