package firestore_test

import accountfixture "github.com/963sup/line-mini-app-bot/internal/bootstrap/testfixture"
import objectcomposition "github.com/963sup/line-mini-app-bot/internal/business/object/composition"

import (
	"fmt"
	discussioncomposition "github.com/963sup/line-mini-app-bot/internal/business/discussion/composition"
	issuecomposition "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
	milestonecomposition "github.com/963sup/line-mini-app-bot/internal/business/milestone/composition"
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

import (
	projectapp "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application"
	projectApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/port"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	membershiptest "github.com/963sup/line-mini-app-bot/internal/business/internal/testfixture"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"

	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	projectdb "github.com/963sup/line-mini-app-bot/internal/business/project/internal/adapter/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/project/internal/adapter/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type sourceAccess struct {
	root   *firestore.DocumentRef
	denied bool
}

func (s *sourceAccess) Authorize(ctx context.Context, actor, id, expectedKind, expectedOwnerID string) (projectDomainEntity.Source, error) {
	if s.denied || actor == "outsider" {
		return projectDomainEntity.Source{}, projectcontract.ErrNotFound
	}
	snap, err := s.root.Collection("repositories").Doc(id).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return projectDomainEntity.Source{}, projectcontract.ErrNotFound
	}
	if err != nil {
		return projectDomainEntity.Source{}, err
	}
	d := snap.Data()
	owner, _ := d["ownerId"].(string)
	kind, _ := d["ownerType"].(string)
	kind = strings.ToLower(kind)
	if d["id"] != id || d["status"] != "ACTIVE" || expectedOwnerID != "" && (expectedOwnerID != owner || expectedKind != kind) {
		return projectDomainEntity.Source{}, projectcontract.ErrNotFound
	}
	return projectDomainEntity.Source{ID: id, OwnerType: kind, OwnerID: owner}, nil
}

type auth struct{}

func (auth) Authenticate(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	a := r.Header.Get("X-Test-Actor")
	if a == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return "", "", false
	}
	return a, "", true
}

func TestSourceHydrationFailurePreservesProjectMetadata(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires an isolated FIRESTORE_EMULATOR_HOST")
	}
	const owner = "a1a1a1a1-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const member = "b2b2b2b2-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	client, err := firestore.NewClient(ctx, "project-decouple-local")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()
	channel := "hydration-test-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	root := client.Collection("channels").Doc(channel)
	gid, rid, iid := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", strings.Repeat("b", 32), strings.Repeat("c", 32)
	if _, err = membershiptest.Organization(ctx, root.Collection("organizations").Doc(gid), owner, member); err != nil {
		t.Fatal(err)
	}
	if _, err = root.Collection("repositories").Doc(rid).Set(ctx, map[string]any{"id": rid, "slug": "fixture-" + rid, "visibility": "private", "ownerType": "ORGANIZATION", "ownerId": gid, "status": "ACTIVE", "version": int64(1)}); err != nil {
		t.Fatal(err)
	}
	issue := root.Collection("repositories").Doc(rid).Collection("issues").Doc(iid)
	issueData := map[string]any{"schemaVersion": int64(1), "id": iid, "repositoryId": rid, "title": "source", "state": "open"}
	if _, err = issue.Set(ctx, issueData); err != nil {
		t.Fatal(err)
	}
	store := &projectdb.Store{Access: projectAccessFixture(t, client, owner, member), OrganizationVisible: (orgcomposition.New(nil, "", orgcomposition.Dependencies{OrganizationMember: (membershipdb.New(nil, "", membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope})).OrganizationMember})).VisibleTo, Sources: projectSourceReaders(client, channel), Client: client, ChannelID: channel}
	svc := &projectapp.Service{AuthorizeOrganization: store.AuthorizeOrganization, Sources: &sourceAccess{root: root}, Store: store}
	created, err := svc.Create(ctx, owner, "organization", gid, "source-failure-key-001", projectDomainEntity.Content{Title: "owned metadata", SourceRepositoryID: rid})
	if err != nil {
		t.Fatal(err)
	}
	added, err := svc.ChangeItem(ctx, owner, "organization", gid, created.ID, iid, true, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = issue.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, owner, "organization", gid, created.ID)
	if err != nil || got.Title != created.Title || got.SourceAvailable || got.IssueCount != 0 || got.CompletedIssueCount != 0 {
		t.Fatalf("source read failure must preserve metadata without partial counts: %+v %v", got, err)
	}
	page, err := svc.List(ctx, owner, "organization", gid, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].SourceAvailable {
		t.Fatalf("source failure hid organization list: %+v %v", page, err)
	}
	updated, err := svc.Update(ctx, owner, "organization", gid, created.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: "updated metadata"}, ExpectedVersion: added.Version})
	if err != nil || updated.Version != added.Version+1 || updated.SourceAvailable {
		t.Fatalf("committed own metadata update failed hydration: %+v %v", updated, err)
	}
	if _, err = svc.Get(ctx, owner, "organization", rid, created.ID); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatalf("repository identifier accepted as owner: %v", err)
	}
	if _, err = svc.ListItems(ctx, owner, "organization", gid, created.ID, ""); !errors.Is(err, projectDomainEntity.ErrInput) {
		t.Fatalf("source item read must still fail: %v", err)
	}
	scope := projectApplicationPort.Scope{OwnerType: "organization", OwnerID: gid, Actor: owner}
	value, err := store.Get(ctx, scope, created.ID)
	if err != nil || value.DefaultRepositoryID != rid || updated.DefaultRepositoryID != "" {
		t.Fatalf("source binding and visible projection: %v, %v", value, err)
	}
	err = store.Progress(ctx, scope, &value)
	if !errors.Is(err, projectDomainEntity.ErrSourceUnavailable) || errors.Is(err, projectDomainEntity.ErrInput) {
		t.Fatalf("source classification must expose only its domain categories: %v", err)
	}
	if _, err = issue.Set(ctx, issueData); err != nil {
		t.Fatal(err)
	}
	items, err := root.Collection("organizations").Doc(gid).Collection("projects").Doc(created.ID).Collection("items").Documents(ctx).GetAll()
	if err != nil || len(items) != 1 {
		t.Fatalf("items fixture: %v %v", items, err)
	}
	if _, err = items[0].Ref.Update(ctx, []firestore.Update{{Path: "schemaVersion", Value: int64(0)}}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Get(ctx, owner, "organization", gid, created.ID); !errors.Is(err, projectDomainEntity.ErrUnavailable) || errors.Is(err, projectDomainEntity.ErrSourceUnavailable) {
		t.Fatalf("own item corruption must fail closed: %v", err)
	}
}

func TestOrganizationProjectStorageAndAuthorization(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires an isolated FIRESTORE_EMULATOR_HOST")
	}
	const projectOwner = "11223344-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const projectMember = "22334455-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client, err := firestore.NewClient(ctx, "project-decouple-local")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()
	channel := "project-test-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	root := client.Collection("channels").Doc(channel)
	gid := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	rid := strings.Repeat("b", 32)
	iid := strings.Repeat("c", 32)
	if _, err = membershiptest.Organization(ctx, root.Collection("organizations").Doc(gid), projectOwner, projectMember); err != nil {
		t.Fatal(err)
	}
	if _, err = root.Collection("repositories").Doc(rid).Set(ctx, map[string]any{"id": rid, "slug": "fixture-" + rid, "visibility": "private", "ownerType": "ORGANIZATION", "ownerId": gid, "status": "ACTIVE", "version": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if err := repocomposition.SeedTestCollaboration(t, ctx, client, channel, rid, projectMember, "read"); err != nil {
		t.Fatal(err)
	}
	issue := root.Collection("repositories").Doc(rid).Collection("issues").Doc(iid)
	sourceData := map[string]any{"schemaVersion": int64(1), "id": iid, "repositoryId": rid, "title": "Source", "state": "open"}
	if _, err = issue.Set(ctx, sourceData); err != nil {
		t.Fatal(err)
	}
	source := &sourceAccess{root: root}
	store := &projectdb.Store{Access: projectAccessFixture(t, client, projectOwner, projectMember), OrganizationVisible: (orgcomposition.New(nil, "", orgcomposition.Dependencies{OrganizationMember: (membershipdb.New(nil, "", membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope})).OrganizationMember})).VisibleTo, Sources: projectSourceReaders(client, channel), Client: client, ChannelID: channel}
	svc := &projectapp.Service{AuthorizeOrganization: store.AuthorizeOrganization, Sources: source, Store: store}
	content := projectDomainEntity.Content{Title: "Organization project", SourceRepositoryID: rid}
	key := "stable-create-key-0001"
	if _, err = svc.Create(ctx, "outsider", "organization", gid, key, content); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatalf("Organization outsider create: %v", err)
	}
	created, err := svc.Create(ctx, projectOwner, "organization", gid, key, content)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = root.Collection("organizations").Doc(gid).Collection("projects").Doc(created.ID).Update(ctx, []firestore.Update{{Path: "baseRole", Value: "read"}}); err != nil {
		t.Fatal(err)
	}
	if created.OwnerID != gid || created.DefaultRepositoryID != rid || created.Version != 1 {
		t.Fatalf("Project owner is Organization; source is a reference: %+v", created)
	}
	if _, err = root.Collection("repositories").Doc(rid).Collection("projects").Doc(created.ID).Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatalf("new Project must not write legacy container: %v", err)
	}
	if _, err = root.Collection("organizations").Doc(gid).Collection("projects").Doc(created.ID).Get(ctx); err != nil {
		t.Fatal(err)
	}
	repoStore := repocomposition.New(client, channel, repocomposition.Dependencies{FormalOwners: projectOrganizationOwner(), CountIssues: issuecomposition.RepositoryIssueCounts, CountDiscussions: discussioncomposition.CountRepositoryDiscussions, CountMilestones: milestonecomposition.CountRepositoryMilestones, CountProjects: store.CountRepositoryProjects})
	repoMux := http.NewServeMux()
	repocomposition.Register(repoMux, repoStore, auth{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/repositories/"+rid+"/statistics", nil)
	req.Header.Set("X-Test-Actor", projectOwner)
	rec := httptest.NewRecorder()
	repoMux.ServeHTTP(rec, req)
	var counts publicapi.RepositoryStatistics
	if err := json.Unmarshal(rec.Body.Bytes(), &counts); rec.Code != http.StatusOK || err != nil || counts.Projects != 1 {
		t.Fatalf("statistics must count new canonical project without legacy copy: %+v %v", counts, err)
	}
	// A replay returns the project created by the first request.
	replay, err := svc.Create(ctx, projectOwner, "organization", gid, key, content)
	if err != nil || replay.ID != created.ID {
		t.Fatalf("owner receipt replay: %+v %v", replay, err)
	}
	var wg sync.WaitGroup
	results := make(chan projectDomainEntity.Project, 3)
	failures := make(chan error, 3)
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := svc.Create(ctx, projectOwner, "organization", gid, key, content)
			if e != nil {
				failures <- e
			} else {
				results <- v
			}
		}()
	}
	wg.Wait()
	close(results)
	close(failures)
	for e := range failures {
		t.Fatal(e)
	}
	for v := range results {
		if v.ID != created.ID {
			t.Fatal("same creation key produced another identity")
		}
	}
	if _, err = svc.Create(ctx, projectOwner, "organization", gid, key, projectDomainEntity.Content{Title: "different", SourceRepositoryID: rid}); !errors.Is(err, projectDomainEntity.ErrCreationConflict) {
		t.Fatalf("key conflict: %v", err)
	}
	if _, err = svc.Update(ctx, projectMember, "organization", gid, created.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: "forbidden"}, ExpectedVersion: 1}); !errors.Is(err, projectDomainEntity.ErrForbidden) {
		t.Fatalf("membership does not grant Project management: %v", err)
	}
	added, err := svc.ChangeItem(ctx, projectOwner, "organization", gid, created.ID, iid, true, 1)
	if err != nil {
		t.Fatal(err)
	}
	if added.Version != 2 || added.IssueCount != 1 || !added.SourceAvailable {
		t.Fatalf("mutation result must preserve live source progress: %+v", added)
	}
	if _, err = svc.ChangeItem(ctx, projectOwner, "organization", gid, created.ID, iid, true, 1); !errors.Is(err, projectDomainEntity.ErrConflict) {
		t.Fatalf("stale version accepted: %v", err)
	}
	page, err := svc.ListItems(ctx, projectMember, "organization", gid, created.ID, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].IssueID != iid || page.Items[0].ID == iid {
		t.Fatalf("independent item identity/source read: %+v %v", page, err)
	}
	current, err := svc.Get(ctx, projectMember, "organization", gid, created.ID)
	if err != nil || current.ID != created.ID || current.Version != 2 || current.IssueCount != 1 {
		t.Fatalf("owner read: %+v %v", current, err)
	}
	mux := http.NewServeMux()
	projecthttp.Register(mux, svc, auth{})
	call := func(method, path, actor, payload string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(payload))
		if actor != "" {
			req.Header.Set("X-Test-Actor", actor)
		}
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var result map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &result)
		return rec.Code, result
	}
	canonicalPath := "/api/v1/owners/organization/" + gid + "/projects/" + created.ID
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/items", ""},
		{"POST", "/items", fmt.Sprintf(`{"issueId":%q,"expectedVersion":2}`, iid)},
		{"DELETE", "/items/" + page.Items[0].ID + "?expectedVersion=2", ""},
		{"DELETE", "/references/" + page.Items[0].ID + "?expectedVersion=2", ""},
		{"GET", "/references/" + page.Items[0].ID + "/inspection-submissions", ""},
		{"POST", "/references/" + page.Items[0].ID + "/inspection-submissions", `{"note":"unauthorized inspection"}`},
	} {
		if code, body := call(tc.method, canonicalPath+tc.path, "outsider", tc.body); code != http.StatusNotFound {
			t.Fatalf("outsider %s %s: %d %+v", tc.method, tc.path, code, body)
		}
	}
	if code, _ := call(http.MethodGet, canonicalPath+"/items", projectMember, ""); code != http.StatusOK {
		t.Fatalf("authorized member list: %d", code)
	}
	unchanged, err := svc.Get(ctx, projectOwner, "organization", gid, created.ID)
	if err != nil || unchanged.Version != created.Version+1 || unchanged.IssueCount != 1 {
		t.Fatalf("denied HTTP operation changed project: %+v %v", unchanged, err)
	}

	{
		path := canonicalPath
		if code, body := call(http.MethodGet, path, projectMember, ""); code != 200 || body["id"] != created.ID || body["version"] != float64(2) || body["issueCount"] != float64(1) {
			t.Fatalf("owner HTTP read %s: %d %+v", path, code, body)
		}
		if code, _ := call(http.MethodGet, path, "", ""); code != 401 {
			t.Fatalf("missing HTTP identity %s: %d", path, code)
		}
		if code, _ := call(http.MethodGet, path, "outsider", ""); code != 404 {
			t.Fatalf("outsider HTTP must deny %s: %d", path, code)
		}
	}
	if code, _ := call(http.MethodPatch, canonicalPath, projectMember, `{"title":"forbidden","body":"","expectedVersion":2}`); code != 403 {
		t.Fatalf("HTTP project creator rule: %d", code)
	}
	if code, _ := call(http.MethodPatch, canonicalPath, projectOwner, `{"title":"stale","body":"","expectedVersion":1}`); code != 409 {
		t.Fatalf("HTTP shared version CAS: %d", code)
	}
	source.denied = true
	statePath := canonicalPath + "/reference-state?itemId=" + page.Items[0].ID + "&desiredPresent=true"
	for _, tc := range []struct {
		actor string
		want  int
	}{{projectOwner, 200}, {projectMember, 403}, {"outsider", 404}} {
		code, body := call(http.MethodGet, statePath, tc.actor, "")
		if code != tc.want {
			t.Fatalf("reference state after source denial: %d %+v", code, body)
		}
		if code == 200 && !reflect.DeepEqual(body, map[string]any{"present": true, "matches": true}) {
			t.Fatalf("unexpected reference state projection: %+v", body)
		}
	}
	metadata, err := svc.Get(ctx, projectOwner, "organization", gid, created.ID)
	if err != nil || metadata.Title != content.Title || metadata.SourceAvailable {
		t.Fatalf("own metadata must survive revoked source rights: %+v %v", metadata, err)
	}
	if _, err = svc.ListItems(ctx, projectOwner, "organization", gid, created.ID, ""); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatalf("source revoke must hide source issues: %v", err)
	}
	if _, err = svc.ChangeItem(ctx, projectOwner, "organization", gid, created.ID, iid, false, 2); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatalf("source revoke must stop source-linked actions: %v", err)
	}
	if _, err = svc.Get(ctx, projectOwner, "organization", rid, created.ID); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatalf("repository scope accepted: %v", err)
	}
	updated, err := svc.Update(ctx, projectOwner, "organization", gid, created.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: "Own edit"}, ExpectedVersion: 2})
	if err != nil || updated.Version != 3 {
		t.Fatalf("own metadata edit independent of source: %+v %v", updated, err)
	}
	snapshot, err := issue.Get(ctx)
	if err != nil || !reflect.DeepEqual(snapshot.Data(), sourceData) {
		t.Fatalf("Project operation mutated source Issue: %+v %v", snapshot, err)
	}
	collectionPath := strings.TrimSuffix(canonicalPath, "/"+created.ID)
	for _, path := range []string{collectionPath, canonicalPath} {
		code, body := call(http.MethodGet, path, projectMember, "")
		if code != http.StatusOK || !strings.Contains(fmt.Sprint(body), created.ID) {
			t.Fatalf("member read %s: %d %+v", path, code, body)
		}
	}
	memberRef := root.Collection("memberships").Doc(firestorekey.Encode("organization", gid, projectMember))
	if _, err := memberRef.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{collectionPath, canonicalPath} {
		code, body := call(http.MethodGet, path, projectMember, "")
		if code != http.StatusNotFound || strings.Contains(fmt.Sprint(body), created.ID) {
			t.Fatalf("revoked member read %s: %d %+v", path, code, body)
		}
	}
	if _, err = root.Collection("organizations").Doc(gid).Update(ctx, []firestore.Update{{Path: "disabled", Value: true}}); err != nil {
		t.Fatal(err)
	}
	if code, body := call(http.MethodGet, statePath, projectOwner, ""); code != http.StatusNotFound {
		t.Fatalf("disabled organization reference state: %d %+v", code, body)
	}
	if _, err = store.RunUpdate(ctx, projectApplicationPort.Scope{OwnerType: "organization", OwnerID: gid, Actor: projectOwner}, created.ID, func(projectApplicationPort.UpdateWork) error {
		t.Fatal("inactive project scope reached update")
		return nil
	}); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatal("disabled organization allowed write", err)
	}
}

func TestPersonalRepositoryAndProject(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "personal-project-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	channel := "personal-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	root := client.Collection("channels").Doc(channel)
	owner, other := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	repos := repocomposition.New(client, channel, repocomposition.Dependencies{})
	for range 2 {
		if err := repos.CreateRepository(ctx, owner, strings.Repeat("c", 32), "個人儲存庫", "USER", owner, "fixture-"+strings.Repeat("c", 32)); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	repocomposition.Register(mux, repos, auth{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/repositories", nil)
	req.Header.Set("X-Test-Actor", owner)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, req)
	var page publicapi.RepositoryPage
	if err := json.Unmarshal(response.Body.Bytes(), &page); response.Code != http.StatusOK || err != nil || len(page.Items) != 1 || page.Items[0].OwnerId != owner {
		t.Fatalf("personal list: %+v %v", page, err)
	}
	rid := page.Items[0].Id
	if _, err = repos.ContentScope(ctx, other, rid); !errors.Is(err, repository.ErrNotFound) {
		t.Fatal("foreign repository read", err)
	}
	access := &sourceAccess{root: root}
	svc := projectapp.Service{Sources: access, Store: &projectdb.Store{Access: projectAccessFixture(t, client, owner, other), Sources: projectSourceReaders(client, channel), Client: client, ChannelID: channel}}
	value, err := svc.Create(ctx, owner, "user", owner, "personal-project-0001", projectDomainEntity.Content{Title: "工程", SourceRepositoryID: rid})
	if err != nil {
		t.Fatal(err)
	}
	// Repeating a sourced creation replays its receipt. Omitting the source
	// selects a separate receipt even when the actor, owner and key are unchanged.
	t.Run("creation key scope on owner route", func(t *testing.T) {
		mux := http.NewServeMux()
		projecthttp.Register(mux, &svc, auth{})
		ownerPath := "/api/v1/owners/user/" + owner + "/projects"
		for _, tc := range []struct {
			path, payload string
			status        int
			replay        bool
		}{
			{ownerPath, `{"title":" 工程 ","body":"","defaultRepositoryId":"` + rid + `"}`, http.StatusOK, true},
			{ownerPath, `{"title":"Different","body":"","defaultRepositoryId":"` + rid + `"}`, http.StatusConflict, false},
			{ownerPath, `{"title":"工程","body":""}`, http.StatusOK, false},
		} {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.payload))
			req.Header.Set("X-Test-Actor", owner)
			req.Header.Set("Idempotency-Key", "personal-project-0001")
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("POST %s: got %d, want %d: %s", tc.path, rec.Code, tc.status, rec.Body)
			}
			var body struct {
				ID    string
				Error struct{ Code string }
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if tc.status == http.StatusConflict {
				if body.Error.Code != "idempotency_conflict" {
					t.Fatalf("changed payload: got %q", body.Error.Code)
				}
			} else if body.ID == "" || (body.ID == value.ID) != tc.replay {
				t.Fatalf("POST %s: got ID %q, original %q, want replay %t", tc.path, body.ID, value.ID, tc.replay)
			}
		}
	})
	filtered, err := svc.List(ctx, owner, "organization", rid, "")
	if !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatalf("repository filter with unsourced sibling: %+v, %v", filtered, err)
	}
	doc, err := root.Collection("users").Doc(owner).Collection("projects").Doc(value.ID).Get(ctx)
	if err != nil || doc.Data()["ownerId"] != owner {
		t.Fatal("personal project storage", err)
	}
	// Multiple source choices share one owner listing. The cursor cannot be
	// replayed against a different owner, even by that owner's own actor.
	for index := 0; index < 19; index++ {
		key := "page-project-key-" + strconv.Itoa(index)
		if _, err := svc.Create(ctx, owner, "user", owner, key, projectDomainEntity.Content{Title: key}); err != nil {
			t.Fatal(err)
		}
	}
	ownerPage, err := svc.List(ctx, owner, "user", owner, "")
	if err != nil || len(ownerPage.Items) != 20 || ownerPage.NextCursor == "" {
		t.Fatalf("owner page: %d projects, cursor %q, error %v", len(ownerPage.Items), ownerPage.NextCursor, err)
	}
	last, err := svc.List(ctx, owner, "user", owner, ownerPage.NextCursor)
	if err != nil || len(last.Items) != 1 || last.NextCursor != "" || last.Items[0].ID <= ownerPage.Items[19].ID {
		t.Fatalf("owner continuation: %+v, %v", last, err)
	}
	if _, err = svc.List(ctx, other, "user", other, ownerPage.NextCursor); !errors.Is(err, projectDomainEntity.ErrInput) {
		t.Fatalf("cursor crossed owner scope: %v", err)
	}
	if _, err = svc.Get(ctx, other, "user", owner, value.ID); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatal("foreign project read", err)
	}
	organization := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	if _, err = membershiptest.Organization(ctx, root.Collection("organizations").Doc(organization), other); err != nil {
		t.Fatal(err)
	}
	orgRepo := strings.Repeat("d", 32)
	orgRepository := root.Collection("repositories").Doc(orgRepo)
	if _, err = orgRepository.Set(ctx, map[string]any{"id": orgRepo, "slug": "fixture-" + orgRepo, "visibility": "private", "ownerType": "ORGANIZATION", "ownerId": organization, "status": "ACTIVE", "version": int64(1)}); err != nil {
		t.Fatal(err)
	}
	if err := SeedTestCollaboration(t, ctx, client, channel, orgRepo, owner, "read"); err != nil {
		t.Fatal(err)
	}
	issue := strings.Repeat("e", 32)
	if _, err = orgRepository.Collection("issues").Doc(issue).Set(ctx, map[string]any{"schemaVersion": 1, "id": issue, "repositoryId": orgRepo, "title": "Organization issue", "state": "open"}); err != nil {
		t.Fatal(err)
	}
	value, err = svc.Update(ctx, owner, "user", owner, value.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: value.Title}, ExpectedVersion: value.Version, LinkRepositoryID: orgRepo})
	if err != nil {
		t.Fatal(err)
	}
	value, err = svc.AddReference(ctx, owner, "user", owner, value.ID, projectDomainEntity.Reference{SourceRepositoryID: orgRepo, SourceType: "issue", SourceID: issue}, value.Version)
	if err != nil {
		t.Fatal(err)
	}
	before, err := svc.ListReferences(ctx, owner, "user", owner, value.ID, "")
	if err != nil || len(before.Items) != 1 || before.Items[0].SourceTitle != "Organization issue" {
		t.Fatal(before, err)
	}
	if err := SeedTestCollaboration(t, ctx, client, channel, orgRepo, owner, ""); err != nil {
		t.Fatal(err)
	}
	after, err := svc.ListReferences(ctx, owner, "user", owner, value.ID, "")
	if err != nil || len(after.Items) != 0 || after.NextCursor != "" {
		t.Fatal(after, err)
	}
	current, err := svc.Get(ctx, owner, "user", owner, value.ID)
	if err != nil || current.OwnerID != owner {
		t.Fatal(current, err)
	}
	repo, err := orgRepository.Get(ctx)
	if err != nil || repo.Data()["ownerId"] != organization {
		t.Fatal("organization repository owner changed", err)
	}
}

func TestCopyPersonalProjectToOrganization(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "project-copy-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Firestore client: %v", err)
		}
	})
	channel := "copy-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	const actor = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const outsider = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	store := &projectdb.Store{Access: projectAccessFixture(t, client, actor, outsider), Sources: projectSourceReaders(client, channel), Client: client, ChannelID: channel, OrganizationVisible: (orgcomposition.New(nil, "", orgcomposition.Dependencies{OrganizationMember: (membershipdb.New(nil, "", membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope})).OrganizationMember})).VisibleTo}
	root := client.Collection("channels").Doc(store.ChannelID)
	// A user and an organization may have identical IDs in separate owner namespaces.
	org := actor
	orgRef := root.Collection("organizations").Doc(org)
	qual := root.Collection("memberships").Doc(firestorekey.Encode("organization", org, actor))
	if _, err = membershiptest.Organization(ctx, orgRef, actor); err != nil {
		t.Fatal(err)
	}
	svc := projectapp.Service{Store: store, Sources: &sourceAccess{root: root}, AuthorizeOrganization: store.AuthorizeOrganization}
	original, err := svc.Create(ctx, actor, "user", actor, "original-make-0001", projectDomainEntity.Content{Title: "Original"})
	if err != nil {
		t.Fatal(err)
	}
	from := root.Collection("users").Doc(actor).Collection("projects").Doc(original.ID)
	fieldID := strings.Repeat("f", 32)
	settings := projectDomainEntity.Settings{Fields: []projectDomainEntity.Field{{ID: fieldID, Name: "Priority", Options: []string{"High", "Low"}}}, Views: []projectDomainEntity.View{{ID: strings.Repeat("a", 32), Name: "Triage", FieldID: fieldID}}}
	original, err = svc.Update(ctx, actor, "user", actor, original.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: original.Title}, ExpectedVersion: original.Version, Settings: &settings})
	if err != nil {
		t.Fatal(err)
	}
	invalid := projectDomainEntity.Settings{Views: settings.Views}
	_, err = svc.Update(ctx, actor, "user", actor, original.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: original.Title}, ExpectedVersion: original.Version, Settings: &invalid})
	if !errors.Is(err, projectDomainEntity.ErrInput) {
		t.Fatal("dangling view reference accepted", err)
	}
	_, err = svc.Update(ctx, actor, "user", actor, original.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: original.Title}, ExpectedVersion: original.Version - 1, Settings: &settings})
	if !errors.Is(err, projectDomainEntity.ErrConflict) {
		t.Fatal("stale settings update accepted", err)
	}
	if _, err = from.Collection("items").Doc("local").Set(ctx, map[string]any{"title": "Private"}); err != nil {
		t.Fatal(err)
	}
	input := projectDomainEntity.Content{Title: "Copy", CopyOwnerType: "user", CopyOwnerID: actor, CopyProjectID: original.ID}
	copy, err := svc.Create(ctx, actor, "organization", org, "project-copy-0001", input)
	if err != nil || copy.ID == original.ID || copy.OwnerID != org || copy.DefaultRepositoryID != "" {
		t.Fatal(copy, err)
	}
	again, err := svc.Create(ctx, actor, "organization", org, "project-copy-0001", input)
	if err != nil || again.ID != copy.ID {
		t.Fatal(again, err)
	}
	dest := orgRef.Collection("projects").Doc(copy.ID)
	if !reflect.DeepEqual(copy.Settings, settings) {
		t.Fatalf("copied settings: %+v", copy.Settings)
	}
	if _, err = dest.Collection("items").Doc("local").Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
	copy.Settings.Fields[0].Name = "Severity"
	_, err = svc.Update(ctx, actor, "organization", org, copy.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: copy.Title}, ExpectedVersion: copy.Version, Settings: &copy.Settings})
	if err != nil {
		t.Fatal(err)
	}
	unchanged, err := svc.Get(ctx, actor, "user", actor, original.ID)
	if err != nil || !reflect.DeepEqual(unchanged.Settings, settings) {
		t.Fatal("copy changed original", err)
	}
	// The outsider can create at the destination, but cannot read the private source.
	control, err := svc.Create(ctx, outsider, "user", outsider, "project-copy-control", projectDomainEntity.Content{Title: "Allowed destination"})
	if err != nil {
		t.Fatal(err)
	}
	outsiderRoot := root.Collection("users").Doc(outsider)
	projects := outsiderRoot.Collection("projects")
	receipts := outsiderRoot.Collection("projectCreationScopes").Doc("without-source").Collection("receipts")
	assertOnlyControl := func() {
		t.Helper()
		for _, entry := range []struct {
			collection *firestore.CollectionRef
			id         string
		}{
			{projects, control.ID}, {receipts, firestorekey.JSONDigest([]string{outsider, "project-copy-control"})},
		} {
			rows, err := entry.collection.Documents(ctx).GetAll()
			if err != nil || len(rows) != 1 || rows[0].Ref.ID != entry.id {
				t.Fatalf("unexpected copy effects on %s: rows=%v err=%v", entry.collection.Path, rows, err)
			}
		}
	}
	assertOnlyControl()
	if _, err = svc.Create(ctx, outsider, "user", outsider, "project-copy-denied", input); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatal("source read should be denied", err)
	}
	assertOnlyControl()
	if _, err = from.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	again, err = svc.Create(ctx, actor, "organization", org, "project-copy-0001", input)
	if err != nil || again.ID != copy.ID {
		t.Fatal("replay must recover the committed copy after source removal", again.ID, err)
	}
	if _, err = svc.Create(ctx, actor, "organization", org, "project-copy-new-0001", input); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatal("a new copy requires an existing source", err)
	}

	input.Title = "Changed"
	if _, err = svc.Create(ctx, actor, "organization", org, "project-copy-0001", input); !errors.Is(err, projectDomainEntity.ErrCreationConflict) {
		t.Fatal(err)
	}
	if _, err = svc.Create(ctx, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "organization", org, "project-copy-0002", input); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatal(err)
	}
	// The destination remains readable after the source organization revokes access.
	orgSource := projectDomainEntity.Content{Title: "Personal copy", CopyOwnerType: "organization", CopyOwnerID: org, CopyProjectID: copy.ID}
	personalCopy, err := svc.Create(ctx, actor, "user", actor, "project-copy-org-0001", orgSource)
	if err != nil {
		t.Fatal(err)
	}
	{
		_, err = qual.Update(ctx, []firestore.Update{{Path: "status", Value: "removed"}, {Path: "version", Value: 2}})
	}
	if err != nil {
		t.Fatal(err)
	}
	stale := projectApplicationPort.Scope{OwnerType: "organization", OwnerID: org, Actor: actor}
	if p, err := store.Get(ctx, stale, copy.ID); !errors.Is(err, projectcontract.ErrNotFound) || p.ID != "" {
		t.Fatalf("revoked organization metadata: %+v %v", p, err)
	}
	if page, err := store.List(ctx, stale, actor, ""); !errors.Is(err, projectcontract.ErrNotFound) || len(page.Items) != 0 {
		t.Fatalf("revoked project listing: %+v %v", page, err)
	}
	again, err = svc.Create(ctx, actor, "user", actor, "project-copy-org-0001", orgSource)
	if err != nil || again.ID != personalCopy.ID {
		t.Fatal("replay must recover from the destination after source access is revoked", again.ID, err)
	}
	if _, err = svc.Create(ctx, actor, "user", actor, "project-copy-org-0002", orgSource); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatal("new copy must still authorize the source", err)
	}
}

func projectSourceReaders(client *firestore.Client, channel string) projectdb.SourceReaders {
	repos := projectRepositoryStore(client, channel)
	return projectdb.SourceReaders{ReadReference: repos.CanReadReference, RepositoryAccess: repos.CanReadOwned, Issue: issuecomposition.ProjectReference, Discussion: discussioncomposition.ProjectReference, Object: func(tx *firestore.Transaction, root *firestore.DocumentRef, repositoryID, id string) (projectcontract.ObjectProgress, error) {
		value, err := objectcomposition.ProjectReference(tx, root, repositoryID, id)
		return projectcontract.ObjectProgress(value), err
	}}
}

func projectRepositoryStore(client *firestore.Client, channel string) *repocomposition.Repositories {
	return repocomposition.New(client, channel, repocomposition.Dependencies{FormalOwners: projectOrganizationOwner()})
}

func projectOrganizationOwner() func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, error) {
	return (orgcomposition.New(nil, "", orgcomposition.Dependencies{OrganizationMember: (membershipdb.New(nil, "", membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope})).OrganizationMember, OpenOrganization: membershipdb.OpenOrganization, ParentIDs: membershipdb.ParentIDs})).FormalOwners
}

func projectAccessFixture(t *testing.T, db *firestore.Client, actors ...string) projectdb.AccessReaders {
	t.Helper()
	return projectdb.AccessReaders{
		ActiveAccount: accountfixture.ActiveAccounts(t, db, actors...), OrganizationOwners: projectOrganizationOwner(),
		MemberGeneration: membershipdb.New(db, "", membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope}).OrganizationMemberGeneration,
	}
}

var SeedTestCollaboration = repocomposition.SeedTestCollaboration
