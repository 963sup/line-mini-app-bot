package firestore

import (
	membershiptest "github.com/963sup/line-mini-app-bot/internal/business/internal/testfixture"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	objecthttp "github.com/963sup/line-mini-app-bot/internal/business/object/internal/adapter/http"
	objectapp "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application"
	objectcommand "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/command"
	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/dto"
	"github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/event"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
)

import (
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/entity"
)

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

const (
	objectOwner       = "00000001-0000-4000-8000-000000000000"
	objectContributor = "00000002-0000-4000-8000-000000000000"
	objectOperator    = "00000003-0000-4000-8000-000000000000"
	templateAuthor    = "00000004-0000-4000-8000-000000000000"
	templateReader    = "00000005-0000-4000-8000-000000000000"
)

// These tests require an explicitly selected loopback emulator, never ADC or a
// production project. Each fixture owns a random project and an expiring context.
func emulatorStore(t *testing.T) (context.Context, *Store, repository.ContentScope) {
	t.Helper()
	host := os.Getenv("FIRESTORE_EMULATOR_HOST")
	if host == "" {
		t.Skip("set FIRESTORE_EMULATOR_HOST to run real Firestore transaction regressions")
	}
	hostname, _, err := net.SplitHostPort(host)
	if err != nil || (hostname != "localhost" && !net.ParseIP(hostname).IsLoopback()) {
		t.Fatal("transaction tests require a loopback emulator endpoint")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	client, err := firestore.NewClient(ctx, "objects-test-"+hex.EncodeToString(random[:]))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	store := &Store{Client: client, ChannelID: "isolated-object-tests"}
	r := repository.ContentScope{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", OwnerID: "11111111-1111-4111-8111-111111111111"}
	root := client.Collection("channels").Doc(store.ChannelID)
	if _, err := membershiptest.Organization(ctx, root.Collection("organizations").Doc(r.OwnerID), objectOwner, objectContributor, objectOperator, templateAuthor, templateReader); err != nil {
		t.Fatal(err)
	}
	repositories := repositoryPermissions(store)
	store.CheckSpaceAssignment = repocomposition.CheckSpaceAssignment
	store.AllowsRepository = repositories.AllowsRepository
	if _, err := store.repositoryRef(r.ID).Set(ctx, map[string]any{"id": r.ID, "slug": "fixture-" + r.ID, "visibility": "private", "ownerType": "ORGANIZATION", "ownerId": r.OwnerID, "version": 1, "status": "ACTIVE"}); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{objectContributor, objectOperator, templateAuthor, templateReader} {
		if err := repocomposition.SeedTestCollaboration(t, ctx, store.Client, store.ChannelID, r.ID, actor, "write"); err != nil {
			t.Fatal(err)
		}
	}
	return ctx, store, r
}

func repositoryPermissions(store *Store) *repocomposition.Repositories {
	return repocomposition.New(store.Client, store.ChannelID, repocomposition.Dependencies{FormalOwners: orgcomposition.New(nil, "", orgcomposition.Dependencies{OrganizationMember: membershipdb.New(nil, "", membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope}).OrganizationMember, OpenOrganization: membershipdb.OpenOrganization, ParentIDs: membershipdb.ParentIDs}).FormalOwners})
}

type candidateActor string

func (a candidateActor) Authenticate(w http.ResponseWriter, _ *http.Request) (string, string, bool) {
	if a == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return "", "", false
	}
	return string(a), "", true
}

type candidateExtraction func(context.Context, string, string, objectdto.Document) (objectdto.CandidateResult, error)

func (f candidateExtraction) PrepareCandidates(ctx context.Context, actor, repository string, doc objectdto.Document) (objectdto.CandidateResult, error) {
	return f(ctx, actor, repository, doc)
}

func TestCandidateExtractionRechecksRepositoryAccessBeforeProvider(t *testing.T) {
	ctx, store, local := emulatorStore(t)
	repos := repositoryPermissions(store)
	const stranger = "22222222-2222-4222-8222-222222222222"
	const foreign = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := repos.CreateRepository(ctx, stranger, foreign, "Other tenant", "USER", stranger, "fixture-"+foreign); err != nil {
		t.Fatal(err)
	}
	if err := repocomposition.SeedTestCollaboration(t, ctx, store.Client, store.ChannelID, local.ID, objectOperator, "read"); err != nil {
		t.Fatal(err)
	}
	var calls int
	service := &objectapp.Service{Repositories: repos, Store: store, CandidatePreparer: candidateExtraction(func(_ context.Context, actor, repository string, doc objectdto.Document) (objectdto.CandidateResult, error) {
		calls++
		if actor != objectOperator || repository != local.ID || doc.Filename != "sample.txt" || string(doc.Data) != "data-for-this-request" {
			t.Fatalf("unexpected decision or document sent to provider: %s/%s/%s", actor, repository, doc.Filename)
		}
		return objectdto.CandidateResult{Candidates: []objectdto.Candidate{{Name: "Candidate"}}}, nil
	})}
	call := func(actor, repository string, want int) {
		t.Helper()
		mux := http.NewServeMux()
		objecthttp.Register(mux, service, candidateActor(actor))
		r := httptest.NewRequest(http.MethodPost, "/api/v1/repositories/"+repository+"/objects/candidates", strings.NewReader(`{"filename":"sample.txt","data":"ZGF0YS1mb3ItdGhpcy1yZXF1ZXN0"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), `"name":"Candidate"`) != (want == http.StatusOK) {
			t.Fatalf("candidate extraction as %s returned %d, want %d: %s", actor, w.Code, want, w.Body)
		}
	}
	ref := store.repositoryRef(local.ID)
	before, err := ref.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	call("", local.ID, http.StatusUnauthorized)
	call(stranger, local.ID, http.StatusNotFound)
	call(objectOperator, foreign, http.StatusNotFound)
	call(objectOperator, local.ID, http.StatusOK)
	if err := repocomposition.SeedTestCollaboration(t, ctx, store.Client, store.ChannelID, local.ID, objectOperator, ""); err != nil {
		t.Fatal(err)
	}
	call(objectOperator, local.ID, http.StatusNotFound)
	after, err := ref.Get(ctx)
	if err != nil || calls != 1 || !after.UpdateTime.Equal(before.UpdateTime) {
		t.Fatalf("denied request reached provider or extraction modified repository: %d (%v)", calls, err)
	}
	for _, id := range []string{local.ID, foreign} {
		for _, name := range []string{"objects", "objectCreationReceipts", "objectTemplates", "objectTemplateCreationReceipts"} {
			if got := collectionCount(t, ctx, store.repositoryRef(id), name); got != 0 {
				t.Fatalf("extraction persisted %s/%s: %d", id, name, got)
			}
		}
	}
}

func TestRevokedObjectReadsRejectPriorScope(t *testing.T) {
	ctx, store, scope := emulatorStore(t)
	object, err := store.Create(ctx, scope, objectOperator, "revocation-read-key", testContent())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(ctx, scope, objectOperator, object.ID); err != nil {
		t.Fatal(err)
	}
	if err := repocomposition.SeedTestCollaboration(t, ctx, store.Client, store.ChannelID, scope.ID, objectOperator, "read"); err != nil {
		t.Fatal(err)
	}
	detail, err := store.Get(ctx, scope, objectOperator, object.ID)
	if err != nil || detail.ViewerCanEdit {
		t.Fatalf("downgraded creator detail: %+v %v", detail, err)
	}
	page, err := store.List(ctx, scope, objectOperator, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].ViewerCanEdit {
		t.Fatalf("downgraded creator list: %+v %v", page, err)
	}
	if err := repocomposition.SeedTestCollaboration(t, ctx, store.Client, store.ChannelID, scope.ID, objectOperator, ""); err != nil {
		t.Fatal(err)
	}
	if item, err := store.Get(ctx, scope, objectOperator, object.ID); !errors.Is(err, objectentity.ErrNotFound) || item.ID != "" {
		t.Fatalf("object: %+v %v", item, err)
	}
	for _, parent := range []string{"", object.ID} {
		if page, err := store.List(ctx, scope, objectOperator, "", parent); !errors.Is(err, objectentity.ErrNotFound) || len(page.Items) != 0 {
			t.Fatalf("list: %+v %v", page, err)
		}
	}
	if page, err := store.ListQuantityChanges(ctx, scope, objectOperator, ""); !errors.Is(err, objectentity.ErrNotFound) || len(page.Items) != 0 {
		t.Fatalf("history: %+v %v", page, err)
	}
	if page, err := store.ListTemplates(ctx, scope, objectOperator, ""); !errors.Is(err, objectentity.ErrNotFound) || len(page.Items) != 0 {
		t.Fatalf("templates: %+v %v", page, err)
	}
	if page, err := store.GetTemplate(ctx, scope, objectOperator, object.ID); !errors.Is(err, objectentity.ErrNotFound) || page.ID != "" {
		t.Fatalf("template: %+v %v", page, err)
	}
}

func testContent() objectentity.Content {
	return objectentity.Content{Name: "Test engineering item", Type: objectentity.TypeNonWork, Quantity: "11", Unit: "SET", SourceDocument: "test-document", SourceRevision: "v0", SourceItemNo: "10"}
}

func collectionCount(t *testing.T, ctx context.Context, parent *firestore.DocumentRef, name string) int {
	t.Helper()
	docs, err := parent.Collection(name).Documents(ctx).GetAll()
	if err != nil {
		t.Fatal(err)
	}
	return len(docs)
}

func TestEmulatorConcurrentCreationAndReceiptReplay(t *testing.T) {
	ctx, store, r := emulatorStore(t)
	content := testContent()
	const callers = 6
	results := make([]objectentity.Object, callers)
	errs := make([]error, callers)
	var group sync.WaitGroup
	start := make(chan struct{})
	for i := range callers {
		group.Go(func() {
			<-start
			results[i], errs[i] = store.Create(ctx, r, objectOwner, "same-creation-key-0001", content)
		})
	}
	close(start)
	group.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %d: %v", i, err)
		}
		if results[i].ID != results[0].ID || results[i].Version != 1 || results[i].Status != "" {
			t.Fatalf("duplicate create produced different resource: %#v", results[i])
		}
	}
	parent := store.repositoryRef(r.ID)
	if n := collectionCount(t, ctx, parent, "objects"); n != 1 {
		t.Fatalf("objects=%d, want 1", n)
	}
	if n := collectionCount(t, ctx, parent, "objectCreationReceipts"); n != 1 {
		t.Fatalf("receipts=%d, want 1", n)
	}
	if n := collectionCount(t, ctx, parent, "resourceNumbers"); n != 0 {
		t.Fatalf("unnumbered objects allocated resource numbers: %d", n)
	}
	changed := content
	changed.Name = "Different intent"
	if _, err := store.Create(ctx, r, objectOwner, "same-creation-key-0001", changed); !errors.Is(err, objectentity.ErrCreationConflict) {
		t.Fatalf("changed payload error=%v", err)
	}
	updated, err := store.Update(ctx, r, objectOwner, results[0].ID, objectentity.Update{Content: changed, ExpectedVersion: 1})
	if err != nil {
		t.Fatal(err)
	}
	replay, err := store.Create(ctx, r, objectOwner, "same-creation-key-0001", content)
	if err != nil || replay.ID != updated.ID || replay.Version != 2 || replay.Name != changed.Name {
		t.Fatalf("replay must return current snapshot: %#v, %v", replay, err)
	}
	other := r
	other.ID = "cccccccccccccccccccccccccccccccc"
	if _, err := store.repositoryRef(other.ID).Set(ctx, map[string]any{"id": other.ID, "slug": "fixture-" + other.ID, "visibility": "private", "ownerType": "ORGANIZATION", "ownerId": other.OwnerID, "version": 1, "status": "ACTIVE"}); err != nil {
		t.Fatal(err)
	}
	independent, err := store.Create(ctx, other, objectOwner, "same-creation-key-0001", content)
	if err != nil || independent.ID == replay.ID {
		t.Fatalf("cross-repository receipt isolation: %#v %v", independent, err)
	}
}

func TestEmulatorContainerAndReceiptFailuresDoNotWrite(t *testing.T) {
	ctx, store, r := emulatorStore(t)
	parent := store.repositoryRef(r.ID)
	for _, mutation := range []map[string]any{
		{"id": r.ID, "slug": "fixture-" + r.ID, "visibility": "private", "ownerType": "ORGANIZATION", "ownerId": r.OwnerID, "version": 1, "status": "INACTIVE"},
		{"id": r.ID, "slug": "fixture-" + r.ID, "visibility": "private", "ownerType": "USER", "ownerId": "dddddddd-dddd-4ddd-8ddd-dddddddddddd", "version": 1, "status": "ACTIVE"},
	} {
		if _, err := parent.Set(ctx, mutation); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Create(ctx, r, objectOwner, "rejected-creation-key", testContent()); !errors.Is(err, objectentity.ErrNotFound) {
			t.Fatalf("container error=%v", err)
		}
		if collectionCount(t, ctx, parent, "objects") != 0 || collectionCount(t, ctx, parent, "objectCreationReceipts") != 0 {
			t.Fatal("rejected creation left resource or receipt")
		}
	}
	if _, err := parent.Set(ctx, map[string]any{"id": r.ID, "slug": "fixture-" + r.ID, "visibility": "private", "ownerType": "ORGANIZATION", "ownerId": r.OwnerID, "version": 1, "status": "ACTIVE"}); err != nil {
		t.Fatal(err)
	}
	rec := parent.Collection("objectCreationReceipts").Doc(firestorekey.JSONDigest([]string{objectOwner, "corrupt-receipt-key"}))
	if _, err := rec.Set(ctx, map[string]any{"schemaVersion": 1, "id": "invalid", "payloadHash": "broken"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, r, objectOwner, "corrupt-receipt-key", testContent()); !errors.Is(err, objectentity.ErrUnavailable) {
		t.Fatalf("corrupt receipt error=%v", err)
	}
	if collectionCount(t, ctx, parent, "objects") != 0 || collectionCount(t, ctx, parent, "objectCreationReceipts") != 1 {
		t.Fatal("receipt failure committed a partial creation")
	}
}

func TestEmulatorUpdateChecksAuthorVersionAndPreservesNoOp(t *testing.T) {
	ctx, store, r := emulatorStore(t)
	original, err := store.Create(ctx, r, objectOwner, "update-creation-key", testContent())
	if err != nil {
		t.Fatal(err)
	}
	input := objectentity.Update{Content: original.Content, ExpectedVersion: 1}
	input.Name = "updated"
	input.SourceDocument = ""
	input.SourceRevision = ""
	input.SourceItemNo = ""
	for _, tc := range []struct {
		actor   string
		version int64
		want    error
	}{{objectContributor, 1, objectentity.ErrForbidden}, {objectOwner, 2, objectentity.ErrConflict}} {
		input.ExpectedVersion = tc.version
		if _, err := store.Update(ctx, r, tc.actor, original.ID, input); !errors.Is(err, tc.want) {
			t.Fatalf("actor %s version %d error=%v", tc.actor, tc.version, err)
		}
	}
	input.ExpectedVersion = 1
	updated, err := store.Update(ctx, r, objectOwner, original.ID, input)
	if err != nil || updated.Version != 2 || updated.SourceDocument != original.SourceDocument || updated.SourceRevision != original.SourceRevision || updated.SourceItemNo != original.SourceItemNo {
		t.Fatalf("update: %#v %v", updated, err)
	}
	ref := store.repositoryRef(r.ID).Collection("objects").Doc(original.ID)
	if n := collectionCount(t, ctx, ref, "changes"); n != 1 {
		t.Fatalf("changes=%d", n)
	}
	input.ExpectedVersion = 2
	noOp, err := store.Update(ctx, r, objectOwner, original.ID, input)
	if err != nil || noOp.Version != 2 || !noOp.UpdatedAt.Equal(updated.UpdatedAt) || collectionCount(t, ctx, ref, "changes") != 1 {
		t.Fatalf("no-op wrote change: %#v %v", noOp, err)
	}
	input.Name = "stale change"
	input.ExpectedVersion = 1
	if _, err := store.Update(ctx, r, objectOwner, original.ID, input); !errors.Is(err, objectentity.ErrConflict) {
		t.Fatalf("stale update error=%v", err)
	}
	stored, err := store.Get(ctx, r, objectOwner, original.ID)
	if err != nil || stored.Name != "updated" || stored.Version != 2 {
		t.Fatalf("failed update changed state: %#v %v", stored, err)
	}
	empty := ""
	input.ExpectedVersion = 2
	input.Sources.SourceDocument = &empty
	cleared, err := store.Update(ctx, r, objectOwner, original.ID, input)
	if err != nil || cleared.SourceDocument != "" || cleared.SourceRevision != original.SourceRevision || cleared.Version != 3 {
		t.Fatalf("explicit clear must preserve omitted provenance: %#v %v", cleared, err)
	}
}

func TestEmulatorListPaginatesWithoutMissingOrDuplicateObjects(t *testing.T) {
	ctx, store, r := emulatorStore(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	if err := store.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		for n := 1; n <= 21; n++ {
			id := fmt.Sprintf("%032x", n)
			item := objectentity.Object{Content: testContent(), ID: id, RepositoryID: r.ID, CreatorID: objectOwner, Version: 1, CreatedAt: now, UpdatedAt: now}
			if err := tx.Set(store.repositoryRef(r.ID).Collection("objects").Doc(id), encode(item)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	first, err := store.List(ctx, r, objectOwner, "")
	if err != nil || len(first.Items) != 20 || first.NextCursor == "" {
		t.Fatalf("first page: %d items, cursor %q, error %v", len(first.Items), first.NextCursor, err)
	}
	second, err := store.List(ctx, r, objectOwner, first.NextCursor)
	if err != nil || len(second.Items) != 1 || second.NextCursor != "" {
		t.Fatalf("second page: %d items, cursor %q, error %v", len(second.Items), second.NextCursor, err)
	}
	all := append(first.Items, second.Items...)
	for i, item := range all {
		want := fmt.Sprintf("%032x", i+1)
		if item.ID != want || item.RepositoryID != r.ID || item.Content != testContent() {
			t.Fatalf("position %d: got %#v, want id %s", i, item, want)
		}
	}
	got, err := store.Get(ctx, r, objectOwner, all[0].ID)
	if err != nil || got.ID != all[0].ID || got.Content != all[0].Content {
		t.Fatalf("get: %#v, error %v", got, err)
	}
	if _, err := store.List(ctx, r, objectContributor, first.NextCursor); !errors.Is(err, objectentity.ErrInput) {
		t.Fatalf("cursor must reject another actor: %v", err)
	}
	other := r
	other.ID = "cccccccccccccccccccccccccccccccc"
	if _, err := store.List(ctx, other, objectOwner, first.NextCursor); !errors.Is(err, objectentity.ErrInput) {
		t.Fatalf("cursor must reject another repository: %v", err)
	}
	if _, err := store.Get(ctx, other, objectOwner, got.ID); !errors.Is(err, objectentity.ErrNotFound) {
		t.Fatalf("get must not leak another repository: %v", err)
	}
}

func TestQuantityHistoryReadsCommittedVersions(t *testing.T) {
	ctx, s, r := emulatorStore(t)
	c := testContent()
	obj, err := s.Create(ctx, r, objectOwner, "history-create-0001", c)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 27 {
		c.Quantity = strconv.Itoa(12 + i)
		obj, err = s.Update(ctx, r, objectOwner, obj.ID, objectentity.Update{Content: c, ExpectedVersion: obj.Version, ActorDisplayName: "測試成員"})
		if err != nil {
			t.Fatal(err)
		}
	}
	// A later edit to another field, a no-op, and a rejected stale write
	// must not appear in quantity history.
	c.Name = "renamed after quantity change"
	obj, err = s.Update(ctx, r, objectOwner, obj.ID, objectentity.Update{Content: c, ExpectedVersion: obj.Version})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Update(ctx, r, objectOwner, obj.ID, objectentity.Update{Content: c, ExpectedVersion: obj.Version}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Update(ctx, r, objectOwner, obj.ID, objectentity.Update{Content: c, ExpectedVersion: 1}); !errors.Is(err, objectentity.ErrConflict) {
		t.Fatal(err)
	}
	page, err := s.ListQuantityChanges(ctx, r, objectOwner, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 25 || page.Items[0].AfterQuantity != "38" || page.Items[0].Actor != "測試成員" || page.Items[0].At.IsZero() || page.Items[0].Name != testContent().Name {
		t.Fatalf("unexpected first page: %+v", page)
	}
	next, err := s.ListQuantityChanges(ctx, r, objectOwner, page.NextCursor)
	if err != nil || len(next.Items) != 2 || next.Items[1].BeforeQuantity != "11" || next.NextCursor != "" {
		t.Fatalf("unexpected next page: %+v %v", next, err)
	}
	if _, err = s.ListQuantityChanges(ctx, r, objectContributor, page.NextCursor); !errors.Is(err, objectentity.ErrInput) {
		t.Fatalf("cursor reused by different actor: %v", err)
	}
	other := *s
	other.ChannelID = "different-channel"
	other.AllowsRepository = repositoryPermissions(&other).AllowsRepository
	if _, err := other.repositoryRef(r.ID).Set(ctx, map[string]any{"id": r.ID, "slug": "fixture-" + r.ID, "visibility": "private", "ownerType": "USER", "ownerId": objectOwner, "version": 1, "status": "ACTIVE"}); err != nil {
		t.Fatal(err)
	}
	otherScope := r
	otherScope.OwnerID = objectOwner
	foreign, err := other.ListQuantityChanges(ctx, otherScope, objectOwner, "")
	if err != nil || len(foreign.Items) != 0 {
		t.Fatalf("channel isolation: %+v %v", foreign, err)
	}
}

func TestQuantityOutboxRetriesCommittedRevision(t *testing.T) {
	ctx, store, repo := emulatorStore(t)
	store.QueueQuantityEvents = true
	obj, err := store.Create(ctx, repo, objectOperator, "quantity-outbox-create", testContent())
	if err != nil {
		t.Fatal(err)
	}
	update := objectentity.Update{Content: obj.Content, ExpectedVersion: obj.Version}
	update.Quantity = "13"
	if _, err = store.Update(ctx, repo, objectOperator, obj.ID, update); err != nil {
		t.Fatal(err)
	}
	var first string
	err = objectcommand.DeliverQuantityEvents(ctx, store, func(_ context.Context, id string, rev event.Revision) error {
		first = id
		if rev.Change.AfterQuantity != "13" || rev.Version != 2 || rev.ObjectID != obj.ID {
			t.Fatal(rev)
		}
		return context.Canceled
	})
	if err != context.Canceled || first == "" {
		t.Fatal(first, err)
	}
	rows, err := store.PendingQuantityEvents(ctx)
	if err != nil || len(rows) != 1 {
		t.Fatal("missing pending revision", err)
	}
	row := rows[0]
	ref := store.quantityOutbox().Doc(row.ID)
	// A confirmation cannot remove a record replaced after selection.
	replacement := row.Revision
	replacement.Change.AfterQuantity = "14"
	if _, err := ref.Set(ctx, replacement); err != nil {
		t.Fatal(err)
	}
	if err := store.AcknowledgeQuantityEvent(ctx, row); err == nil {
		t.Fatal("stale acknowledgement deleted replacement")
	}
	foreign := *store
	foreign.ChannelID = store.ChannelID + "-other"
	if err := foreign.AcknowledgeQuantityEvent(ctx, row); !errors.Is(err, objectentity.ErrInput) {
		t.Fatal("wrong-channel acknowledgement", err)
	}
	count := 0
	for i := 0; i < 2; i++ {
		err = objectcommand.DeliverQuantityEvents(ctx, store, func(_ context.Context, id string, rev event.Revision) error {
			if id != first {
				t.Fatal(id)
			}
			count++
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatal(count)
	}
}

func TestOutboxProgressesPastMalformedAndRejectedEvents(t *testing.T) {
	ctx, s, _ := emulatorStore(t)
	revision := event.Revision{ChannelID: s.ChannelID, Version: 2, ObjectID: strings.Repeat("b", 32), RepositoryID: strings.Repeat("a", 32)}
	missingTime := revision
	missingTime.Version++
	missingTimeID := quantityEventID(missingTime)
	revision.OccurredAt = "2026-01-01T00:00:00Z"
	rejected := quantityEventID(revision)
	next := revision
	next.Version = missingTime.Version + 1
	accepted := quantityEventID(next)
	for id, rev := range map[string]any{"a": map[string]any{"Version": "wrong"}, rejected: revision, missingTimeID: missingTime, accepted: next, "incorrect-path": next} {
		if _, err := s.quantityOutbox().Doc(id).Set(ctx, rev); err != nil {
			t.Fatal(err)
		}
	}
	delivered := ""
	err := objectcommand.DeliverQuantityEvents(ctx, s, func(ctx context.Context, id string, rev event.Revision) error {
		if id == rejected {
			return context.DeadlineExceeded
		}
		if id != accepted || rev.OccurredAt != next.OccurredAt {
			t.Fatalf("unexpected event %q at %q", id, rev.OccurredAt)
		}
		delivered = id
		return nil
	})
	if err == nil || delivered != accepted {
		t.Fatalf("failure isolation: delivered=%q err=%v", delivered, err)
	}
	rows, err := s.PendingQuantityEvents(ctx)
	if err != nil || len(rows) != 4 {
		t.Fatalf("restart scan: %+v %v", rows, err)
	}
}

func TestConcurrentQuantityClaimFencesPublisher(t *testing.T) {
	ctx, store, _ := emulatorStore(t)
	rev := event.Revision{OccurredAt: "2026-01-01T00:00:00Z", ChannelID: store.ChannelID, Version: 2, ObjectID: strings.Repeat("c", 32), RepositoryID: strings.Repeat("a", 32)}
	if _, err := store.quantityOutbox().Doc(quantityEventID(rev)).Set(ctx, rev); err != nil {
		t.Fatal(err)
	}
	rows, err := store.PendingQuantityEvents(ctx)
	if err != nil || len(rows) != 1 {
		t.Fatalf("pending %v %v", rows, err)
	}
	type result struct {
		item event.PendingRevision
		ok   bool
		err  error
	}
	done := make(chan result, 2)
	for range 2 {
		go func() { item, ok, err := store.ClaimQuantityEvent(ctx, rows[0]); done <- result{item, ok, err} }()
	}
	var winner event.PendingRevision
	n := 0
	for range 2 {
		r := <-done
		if r.err != nil {
			t.Fatal(r.err)
		}
		if r.ok {
			n++
			winner = r.item
		}
	}
	if n != 1 {
		t.Fatalf("publish grants = %d", n)
	}
	current, err := store.PendingQuantityEvents(ctx)
	if err != nil || len(current) != 1 {
		t.Fatal(current, err)
	}
	if _, ok, err := store.ClaimQuantityEvent(ctx, current[0]); ok || err != nil {
		t.Fatalf("fresh overlapping claim %v %v", ok, err)
	}
	// A crashed publisher can be replaced after its claim expires. Its
	// original acknowledgement cannot remove the replacement's event.
	if _, err := store.quantityOutbox().Doc(winner.ID).Update(ctx, []firestore.Update{{Path: "deliveryClaimedAt", Value: time.Now().Add(-2 * time.Minute)}}); err != nil {
		t.Fatal(err)
	}
	expired, err := store.PendingQuantityEvents(ctx)
	if err != nil || len(expired) != 1 {
		t.Fatal(expired, err)
	}
	replacement, ok, err := store.ClaimQuantityEvent(ctx, expired[0])
	if err != nil || !ok {
		t.Fatalf("expired claim %v %v", ok, err)
	}
	if err := store.AcknowledgeQuantityEvent(ctx, winner); err == nil {
		t.Fatal("stale publisher removed new claim")
	}
	if err := store.AcknowledgeQuantityEvent(ctx, replacement); err != nil {
		t.Fatal(err)
	}
}
