package firestore_test

import objectdb "github.com/963sup/line-mini-app-bot/internal/business/object/adapter/firestore"

import (
	projectgroup "github.com/963sup/line-mini-app-bot/internal/business/project/adapter/group"
	repositoryApplication "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	projectApplication "github.com/963sup/line-mini-app-bot/internal/business/project/application"
	projectApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/project/application/port"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/domain/entity"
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

	db "cloud.google.com/go/firestore"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"

	discussiondb "github.com/963sup/line-mini-app-bot/internal/business/discussion/adapter/firestore"
	issuedb "github.com/963sup/line-mini-app-bot/internal/business/issue/adapter/firestore"
	spaceDB "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/firestore/group"
	groupquery "github.com/963sup/line-mini-app-bot/internal/business/team/application/query"
	groupevent "github.com/963sup/line-mini-app-bot/internal/business/team/domain/event"

	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/firestore"
	projectDB "github.com/963sup/line-mini-app-bot/internal/business/project/adapter/firestore"
	projectHTTP "github.com/963sup/line-mini-app-bot/internal/business/project/adapter/http"

	repoDB "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type membership struct{}

func (membership) IsMember(_ context.Context, _, actor string) (bool, error) {
	return actor != "outsider", nil
}

type sourceAccess struct {
	root               *db.DocumentRef
	denied             bool
	deniedRepositoryID string
}

func (s *sourceAccess) Authorize(ctx context.Context, actor, id, expectedOwnerID string) (projectDomainEntity.Source, error) {
	if s.denied || id == s.deniedRepositoryID || actor == "outsider" {
		return projectDomainEntity.Source{}, projectDomainEntity.ErrNotFound
	}
	snap, err := s.root.Collection("repositories").Doc(id).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return projectDomainEntity.Source{}, projectDomainEntity.ErrNotFound
	}
	if err != nil {
		return projectDomainEntity.Source{}, err
	}
	d := snap.Data()
	owner, _ := d["ownerId"].(string)
	if d["id"] != id || d["status"] != "ACTIVE" || expectedOwnerID != "" && expectedOwnerID != owner {
		return projectDomainEntity.Source{}, projectDomainEntity.ErrNotFound
	}
	return projectDomainEntity.Source{ID: id, OwnerID: owner}, nil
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
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	client, err := db.NewClient(ctx, "project-decouple-local")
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
	gid, rid, iid := "C"+strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32)
	groups := &spaceDB.Store{Client: client, ChannelID: channel}
	if err = groups.Observe(ctx, groupevent.Observation{GroupID: gid, Status: "ACTIVE", EventID: "join", At: time.Now().UTC(), Users: []string{"owner"}}); err != nil {
		t.Fatal(err)
	}
	if _, err = root.Collection("repositories").Doc(rid).Set(ctx, map[string]any{"id": rid, "ownerId": gid, "status": "ACTIVE", "version": int64(1)}); err != nil {
		t.Fatal(err)
	}
	issue := root.Collection("repositories").Doc(rid).Collection("issues").Doc(iid)
	issueData := map[string]any{"schemaVersion": int64(1), "id": iid, "repositoryId": rid, "title": "source", "state": "open"}
	if _, err = issue.Set(ctx, issueData); err != nil {
		t.Fatal(err)
	}
	store := &projectDB.Store{Sources: projectSourceReaders(client, channel), Client: client, ChannelID: channel}
	svc := &projectApplication.Service{Groups: projectgroup.Access{Groups: &groupquery.Service{Store: groups, Membership: membership{}}}, Sources: &sourceAccess{root: root}, Store: store}
	created, err := svc.Create(ctx, "owner", gid, "source-failure-key-001", projectDomainEntity.Content{Title: "owned metadata", SourceRepositoryID: rid})
	if err != nil {
		t.Fatal(err)
	}
	added, err := svc.ChangeItem(ctx, "owner", gid, created.ID, iid, true, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = issue.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, "owner", gid, created.ID)
	if err != nil || got.Title != created.Title || got.SourceAvailable || got.IssueCount != 0 || got.CompletedIssueCount != 0 {
		t.Fatalf("source read failure must preserve metadata without partial counts: %+v %v", got, err)
	}
	page, err := svc.List(ctx, "owner", gid, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].SourceAvailable {
		t.Fatalf("source failure hid Group list: %+v %v", page, err)
	}
	updated, err := svc.Update(ctx, "owner", gid, created.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: "updated metadata"}, ExpectedVersion: added.Version})
	if err != nil || updated.Version != added.Version+1 || updated.SourceAvailable {
		t.Fatalf("committed own metadata update failed hydration: %+v %v", updated, err)
	}
	if _, err = svc.Get(ctx, "owner", rid, created.ID); !errors.Is(err, projectDomainEntity.ErrInput) {
		t.Fatalf("legacy source error changed: %v", err)
	}
	if _, err = svc.ListItems(ctx, "owner", gid, created.ID, ""); !errors.Is(err, projectDomainEntity.ErrInput) {
		t.Fatalf("source item read must still fail: %v", err)
	}
	value := updated
	err = store.Progress(ctx, projectApplicationPort.Scope{OwnerID: gid, Actor: "owner"}, &value)
	if !errors.Is(err, projectDomainEntity.ErrSourceUnavailable) || errors.Is(err, projectDomainEntity.ErrInput) {
		t.Fatalf("source classification must expose only its domain categories: %v", err)
	}
	if _, err = issue.Set(ctx, issueData); err != nil {
		t.Fatal(err)
	}
	items, err := root.Collection("groups").Doc(gid).Collection("projects").Doc(created.ID).Collection("items").Documents(ctx).GetAll()
	if err != nil || len(items) != 1 {
		t.Fatalf("items fixture: %v %v", items, err)
	}
	if _, err = items[0].Ref.Update(ctx, []db.Update{{Path: "schemaVersion", Value: int64(0)}}); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Get(ctx, "owner", gid, created.ID); !errors.Is(err, projectDomainEntity.ErrUnavailable) || errors.Is(err, projectDomainEntity.ErrSourceUnavailable) {
		t.Fatalf("own item corruption must fail closed: %v", err)
	}
}

func TestOwnerProjectStorageRightsAndLegacyAlias(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires an isolated FIRESTORE_EMULATOR_HOST")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client, err := db.NewClient(ctx, "project-decouple-local")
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
	gid := "C" + strings.Repeat("a", 32)
	rid := strings.Repeat("b", 32)
	iid := strings.Repeat("c", 32)
	ss := &spaceDB.Store{Client: client, ChannelID: channel}
	if err = ss.Observe(ctx, groupevent.Observation{GroupID: gid, Status: "ACTIVE", EventID: "join", At: time.Now().UTC(), Users: []string{"owner", "member"}}); err != nil {
		t.Fatal(err)
	}
	if _, err = root.Collection("repositories").Doc(rid).Set(ctx, map[string]any{"id": rid, "ownerId": gid, "status": "ACTIVE", "version": int64(1)}); err != nil {
		t.Fatal(err)
	}
	issue := root.Collection("repositories").Doc(rid).Collection("issues").Doc(iid)
	sourceData := map[string]any{"schemaVersion": int64(1), "id": iid, "repositoryId": rid, "title": "Source", "state": "open"}
	if _, err = issue.Set(ctx, sourceData); err != nil {
		t.Fatal(err)
	}
	source := &sourceAccess{root: root}
	store := &projectDB.Store{Sources: projectSourceReaders(client, channel), Client: client, ChannelID: channel}
	svc := &projectApplication.Service{Groups: projectgroup.Access{Groups: &groupquery.Service{Store: ss, Membership: membership{}}}, Sources: source, Store: store}
	content := projectDomainEntity.Content{Title: "Group project", SourceRepositoryID: rid}
	key := "stable-create-key-0001"
	if _, err = svc.Create(ctx, "outsider", gid, key, content); !errors.Is(err, projectDomainEntity.ErrNotFound) {
		t.Fatalf("Group outsider create: %v", err)
	}
	created, err := svc.Create(ctx, "owner", gid, key, content)
	if err != nil {
		t.Fatal(err)
	}
	if created.OwnerID != gid || created.DefaultRepositoryID != rid || created.Version != 1 {
		t.Fatalf("Project owner is Group; source is a reference: %+v", created)
	}
	if _, err = root.Collection("repositories").Doc(rid).Collection("projects").Doc(created.ID).Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatalf("new Project must not write legacy container: %v", err)
	}
	if _, err = root.Collection("groups").Doc(gid).Collection("projects").Doc(created.ID).Get(ctx); err != nil {
		t.Fatal(err)
	}
	repoStore := &repoDB.Store{Client: client, ChannelID: channel, CountIssues: issuedb.CountRepositoryIssues, CountDiscussions: discussiondb.CountRepositoryDiscussions, CountProjects: store.CountRepositoryProjects}
	counts, err := repoStore.Statistics(ctx, repositoryDomainEntity.Repository{ID: rid, OwnerID: gid, Status: "ACTIVE"})
	if err != nil || counts.Projects != 1 {
		t.Fatalf("statistics must count new canonical project without legacy copy: %+v %v", counts, err)
	}
	// Old and new endpoints share the exact creation receipt and aggregate identity.
	replay, err := svc.Create(ctx, "owner", rid, key, projectDomainEntity.Content{Title: content.Title})
	if err != nil || replay.ID != created.ID {
		t.Fatalf("legacy receipt replay: %+v %v", replay, err)
	}
	var wg sync.WaitGroup
	results := make(chan projectDomainEntity.Project, 3)
	failures := make(chan error, 3)
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := svc.Create(ctx, "owner", gid, key, content)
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
	if _, err = svc.Create(ctx, "owner", gid, key, projectDomainEntity.Content{Title: "different", SourceRepositoryID: rid}); !errors.Is(err, projectDomainEntity.ErrCreationConflict) {
		t.Fatalf("key conflict: %v", err)
	}
	if _, err = svc.Update(ctx, "member", gid, created.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: "forbidden"}, ExpectedVersion: 1}); !errors.Is(err, projectDomainEntity.ErrForbidden) {
		t.Fatalf("membership does not grant Project management: %v", err)
	}
	added, err := svc.ChangeItem(ctx, "owner", gid, created.ID, iid, true, 1)
	if err != nil {
		t.Fatal(err)
	}
	if added.Version != 2 || added.IssueCount != 1 || !added.SourceAvailable {
		t.Fatalf("mutation result must preserve live source progress: %+v", added)
	}
	if _, err = svc.ChangeItem(ctx, "owner", rid, created.ID, iid, true, 1); !errors.Is(err, projectDomainEntity.ErrConflict) {
		t.Fatalf("legacy CAS must share new version: %v", err)
	}
	page, err := svc.ListItems(ctx, "member", gid, created.ID, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].IssueID != iid || page.Items[0].ID == iid {
		t.Fatalf("independent item identity/source read: %+v %v", page, err)
	}
	legacy, err := svc.Get(ctx, "member", rid, created.ID)
	if err != nil || legacy.ID != created.ID || legacy.Version != 2 || legacy.IssueCount != 1 {
		t.Fatalf("legacy read alias: %+v %v", legacy, err)
	}
	mux := http.NewServeMux()
	projectHTTP.Register(mux, svc, auth{})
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
	canonicalPath := "/api/v1/owners/" + gid + "/projects/" + created.ID
	legacyPath := "/api/v1/repositories/" + rid + "/projects/" + created.ID
	if code, _ := call(http.MethodGet, canonicalPath, "member", ""); code != 400 {
		t.Fatalf("group Owner accepted: %d", code)
	}
	for _, path := range []string{legacyPath} {
		if code, body := call(http.MethodGet, path, "member", ""); code != 200 || body["id"] != created.ID || body["version"] != float64(2) || body["issueCount"] != float64(1) {
			t.Fatalf("canonical/legacy HTTP read alias %s: %d %+v", path, code, body)
		}
		if code, _ := call(http.MethodGet, path, "", ""); code != 401 {
			t.Fatalf("missing HTTP identity %s: %d", path, code)
		}
		if code, _ := call(http.MethodGet, path, "outsider", ""); code != 404 {
			t.Fatalf("outsider HTTP must deny %s: %d", path, code)
		}
	}
	if code, _ := call(http.MethodPatch, legacyPath, "member", `{"title":"forbidden","body":"","expectedVersion":2}`); code != 403 {
		t.Fatalf("HTTP project creator rule: %d", code)
	}
	if code, _ := call(http.MethodPatch, legacyPath, "owner", `{"title":"stale","body":"","expectedVersion":1}`); code != 409 {
		t.Fatalf("HTTP shared version CAS: %d", code)
	}
	source.denied = true
	metadata, err := svc.Get(ctx, "owner", gid, created.ID)
	if err != nil || metadata.Title != content.Title || metadata.SourceAvailable {
		t.Fatalf("own metadata must survive revoked source rights: %+v %v", metadata, err)
	}
	if _, err = svc.ListItems(ctx, "owner", gid, created.ID, ""); !errors.Is(err, projectDomainEntity.ErrNotFound) {
		t.Fatalf("source revoke must hide source issues: %v", err)
	}
	if _, err = svc.ChangeItem(ctx, "owner", gid, created.ID, iid, false, 2); !errors.Is(err, projectDomainEntity.ErrNotFound) {
		t.Fatalf("source revoke must stop source-linked actions: %v", err)
	}
	if _, err = svc.Get(ctx, "owner", rid, created.ID); !errors.Is(err, projectDomainEntity.ErrNotFound) {
		t.Fatalf("legacy source-scoped read retains denial: %v", err)
	}
	updated, err := svc.Update(ctx, "owner", gid, created.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: "Own edit"}, ExpectedVersion: 2})
	if err != nil || updated.Version != 3 {
		t.Fatalf("own metadata edit independent of source: %+v %v", updated, err)
	}
	snapshot, err := issue.Get(ctx)
	if err != nil || !reflect.DeepEqual(snapshot.Data(), sourceData) {
		t.Fatalf("Project operation mutated source Issue: %+v %v", snapshot, err)
	}
	// Unrelated or obsolete routing metadata cannot redirect the canonical Group.
	if _, err = root.Collection("projectStorage").Doc(rid).Set(ctx, map[string]any{"location": "legacy", "locked": true}); err != nil {
		t.Fatal(err)
	}
	own, err := svc.Get(ctx, "owner", gid, created.ID)
	if err != nil || own.Title != updated.Title {
		t.Fatal(own, err)
	}
	if _, err = root.Collection("groups").Doc(gid).Update(ctx, []db.Update{{Path: "status", Value: "INACTIVE"}}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.RunUpdate(ctx, projectApplicationPort.Scope{OwnerID: gid, Actor: "owner"}, created.ID, func(projectApplicationPort.UpdateWork) error {
		t.Fatal("inactive project scope reached update")
		return nil
	}); !errors.Is(err, projectDomainEntity.ErrNotFound) {
		t.Fatal("inactive Group allowed write", err)
	}
}

func TestPersonalRepositoryAndProject(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx := t.Context()
	client, err := db.NewClient(ctx, "personal-project-test")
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
	owner, other := "U"+strings.Repeat("a", 32), "U"+strings.Repeat("b", 32)
	repos := &repoDB.Store{Client: client, ChannelID: channel}
	seen := repositoryDomainEntity.PersonalObservation{OwnerID: owner, Name: "個人儲存庫", EventID: "follow", At: time.Now()}
	for range 2 {
		if err := repos.ObservePersonal(ctx, seen); err != nil {
			t.Fatal(err)
		}
	}
	catalog := repositoryApplication.Service{Store: repos}
	page, err := catalog.List(ctx, owner, "", "")
	if err != nil || len(page.Items) != 1 || page.Items[0].OwnerID != owner {
		t.Fatalf("personal list: %+v %v", page, err)
	}
	rid := page.Items[0].ID
	if _, err = catalog.Get(ctx, other, rid); !errors.Is(err, repositoryDomainEntity.ErrNotFound) {
		t.Fatal("foreign repository read", err)
	}
	access := &sourceAccess{root: root}
	svc := projectApplication.Service{Groups: projectgroup.Access{Groups: &groupquery.Service{}}, Sources: access, Store: &projectDB.Store{Sources: projectSourceReaders(client, channel), Client: client, ChannelID: channel}}
	value, err := svc.Create(ctx, owner, owner, "personal-project-0001", projectDomainEntity.Content{Title: "工程", SourceRepositoryID: rid})
	if err != nil {
		t.Fatal(err)
	}
	// Both public routes replay the same sourced creation. Omitting the source
	// selects a separate receipt even when the actor, owner and key are unchanged.
	t.Run("creation key scope across HTTP routes", func(t *testing.T) {
		mux := http.NewServeMux()
		projectHTTP.Register(mux, &svc, auth{})
		legacyPath := "/api/v1/repositories/" + rid + "/projects"
		ownerPath := "/api/v1/owners/" + owner + "/projects"
		for _, tc := range []struct {
			path, payload string
			status        int
			replay        bool
		}{
			{legacyPath, `{"title":"工程","body":""}`, http.StatusOK, true},
			{ownerPath, `{"title":" 工程 ","body":"","defaultRepositoryId":"` + rid + `"}`, http.StatusOK, true},
			{legacyPath, `{"title":"Different","body":""}`, http.StatusConflict, false},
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
	doc, err := root.Collection("users").Doc(owner).Collection("projects").Doc(value.ID).Get(ctx)
	if err != nil || doc.Data()["ownerId"] != owner {
		t.Fatal("personal project storage", err)
	}
	if _, err = svc.Get(ctx, other, owner, value.ID); !errors.Is(err, projectDomainEntity.ErrNotFound) {
		t.Fatal("foreign project read", err)
	}
	group := "C" + strings.Repeat("c", 32)
	groupRepo := strings.Repeat("d", 32)
	groupDoc := root.Collection("repositories").Doc(groupRepo)
	if _, err = groupDoc.Set(ctx, map[string]any{"id": groupRepo, "ownerId": group, "status": "ACTIVE"}); err != nil {
		t.Fatal(err)
	}
	issue := strings.Repeat("e", 32)
	if _, err = groupDoc.Collection("issues").Doc(issue).Set(ctx, map[string]any{"schemaVersion": 1, "id": issue, "repositoryId": groupRepo, "title": "Group issue", "state": "open"}); err != nil {
		t.Fatal(err)
	}
	value, err = svc.Update(ctx, owner, owner, value.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: value.Title}, ExpectedVersion: value.Version, LinkRepositoryID: groupRepo})
	if err != nil {
		t.Fatal(err)
	}
	value, err = svc.AddReference(ctx, owner, owner, value.ID, projectDomainEntity.Reference{SourceRepositoryID: groupRepo, SourceType: "issue", SourceID: issue}, value.Version)
	if err != nil {
		t.Fatal(err)
	}
	before, err := svc.ListReferences(ctx, owner, owner, value.ID, "")
	if err != nil || len(before.Items) != 1 || before.Items[0].SourceTitle != "Group issue" {
		t.Fatal(before, err)
	}
	access.deniedRepositoryID = groupRepo
	after, err := svc.ListReferences(ctx, owner, owner, value.ID, "")
	if err != nil || len(after.Items) != 1 || !after.Items[0].SourceUnavailable || after.Items[0].SourceTitle != "" {
		t.Fatal(after, err)
	}
	current, err := svc.Get(ctx, owner, owner, value.ID)
	if err != nil || current.OwnerID != owner {
		t.Fatal(current, err)
	}
	repo, err := groupDoc.Get(ctx)
	if err != nil || repo.Data()["ownerId"] != group {
		t.Fatal("group repository owner changed", err)
	}
}

func TestCopyPersonalProjectToOrganization(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	t.Run("legacy", func(t *testing.T) { copyPersonalProjectToOrganization(t, false) })
	t.Run("membership", func(t *testing.T) { copyPersonalProjectToOrganization(t, true) })
}

func copyPersonalProjectToOrganization(t *testing.T, formal bool) {
	ctx := t.Context()
	client, err := db.NewClient(ctx, "project-copy-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Firestore client: %v", err)
		}
	})
	channel := "copy-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	store := &projectDB.Store{Sources: projectSourceReaders(client, channel), Client: client, ChannelID: channel, OrganizationVisible: (orgdb.Store{OrganizationMember: membershipdb.OrganizationMember}).VisibleTo}
	root := client.Collection("channels").Doc(store.ChannelID)
	actor := "U" + strings.Repeat("a", 32)
	org := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	orgRef := root.Collection("organizations").Doc(org)
	fields := map[string]any{"ownerUserId": actor}
	qual := root.Collection("memberships").Doc(firestorekey.Encode("organization", org, actor))
	if formal {
		fields["membershipMode"] = "membership"
		if _, err := qual.Set(ctx, map[string]any{"status": "active", "role": "member", "generation": 1, "version": 1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := orgRef.Set(ctx, fields); err != nil {
		t.Fatal(err)
	}
	svc := projectApplication.Service{Store: store, Sources: &sourceAccess{root: root}, AuthorizeOrganization: store.AuthorizeOrganization}
	original, err := svc.Create(ctx, actor, actor, "original-make-0001", projectDomainEntity.Content{Title: "Original"})
	if err != nil {
		t.Fatal(err)
	}
	from := root.Collection("users").Doc(actor).Collection("projects").Doc(original.ID)
	fieldID := strings.Repeat("f", 32)
	settings := projectDomainEntity.Settings{Fields: []projectDomainEntity.Field{{ID: fieldID, Name: "Priority", Options: []string{"High", "Low"}}}, Views: []projectDomainEntity.View{{ID: strings.Repeat("a", 32), Name: "Triage", FieldID: fieldID}}}
	original, err = svc.Update(ctx, actor, actor, original.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: original.Title}, ExpectedVersion: original.Version, Settings: &settings})
	if err != nil {
		t.Fatal(err)
	}
	invalid := projectDomainEntity.Settings{Views: settings.Views}
	_, err = svc.Update(ctx, actor, actor, original.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: original.Title}, ExpectedVersion: original.Version, Settings: &invalid})
	if !errors.Is(err, projectDomainEntity.ErrInput) {
		t.Fatal("dangling view reference accepted", err)
	}
	_, err = svc.Update(ctx, actor, actor, original.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: original.Title}, ExpectedVersion: original.Version - 1, Settings: &settings})
	if !errors.Is(err, projectDomainEntity.ErrConflict) {
		t.Fatal("stale settings update accepted", err)
	}
	if _, err = from.Collection("items").Doc("local").Set(ctx, map[string]any{"title": "Private"}); err != nil {
		t.Fatal(err)
	}
	input := projectDomainEntity.Content{Title: "Copy", CopyOwnerID: actor, CopyProjectID: original.ID}
	copy, err := svc.Create(ctx, actor, org, "project-copy-0001", input)
	if err != nil || copy.ID == original.ID || copy.OwnerID != org || copy.DefaultRepositoryID != "" {
		t.Fatal(copy, err)
	}
	again, err := svc.Create(ctx, actor, org, "project-copy-0001", input)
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
	_, err = svc.Update(ctx, actor, org, copy.ID, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: copy.Title}, ExpectedVersion: copy.Version, Settings: &copy.Settings})
	if err != nil {
		t.Fatal(err)
	}
	unchanged, err := svc.Get(ctx, actor, actor, original.ID)
	if err != nil || !reflect.DeepEqual(unchanged.Settings, settings) {
		t.Fatal("copy changed original", err)
	}
	outsider := "U" + strings.Repeat("b", 32)
	if _, err = svc.Create(ctx, outsider, outsider, "project-copy-denied", input); !errors.Is(err, projectDomainEntity.ErrNotFound) {
		t.Fatal("source read should be denied", err)
	}
	if _, err = from.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	again, err = svc.Create(ctx, actor, org, "project-copy-0001", input)
	if err != nil || again.ID != copy.ID {
		t.Fatal("replay must recover the committed copy after source removal", again.ID, err)
	}
	if _, err = svc.Create(ctx, actor, org, "project-copy-new-0001", input); !errors.Is(err, projectDomainEntity.ErrNotFound) {
		t.Fatal("a new copy requires an existing source", err)
	}

	input.Title = "Changed"
	if _, err = svc.Create(ctx, actor, org, "project-copy-0001", input); !errors.Is(err, projectDomainEntity.ErrCreationConflict) {
		t.Fatal(err)
	}
	if _, err = svc.Create(ctx, "U"+strings.Repeat("b", 32), org, "project-copy-0002", input); !errors.Is(err, projectDomainEntity.ErrNotFound) {
		t.Fatal(err)
	}
	// The destination remains readable after the source organization revokes access.
	orgSource := projectDomainEntity.Content{Title: "Personal copy", CopyOwnerID: org, CopyProjectID: copy.ID}
	personalCopy, err := svc.Create(ctx, actor, actor, "project-copy-org-0001", orgSource)
	if err != nil {
		t.Fatal(err)
	}
	if formal {
		_, err = qual.Update(ctx, []db.Update{{Path: "status", Value: "removed"}, {Path: "version", Value: 2}})
	} else {
		_, err = orgRef.Set(ctx, map[string]any{"ownerUserId": outsider})
	}
	if err != nil {
		t.Fatal(err)
	}
	again, err = svc.Create(ctx, actor, actor, "project-copy-org-0001", orgSource)
	if err != nil || again.ID != personalCopy.ID {
		t.Fatal("replay must recover from the destination after source access is revoked", again.ID, err)
	}
	if _, err = svc.Create(ctx, actor, actor, "project-copy-org-0002", orgSource); !errors.Is(err, projectDomainEntity.ErrNotFound) {
		t.Fatal("new copy must still authorize the source", err)
	}

}

// Some compatibility fixtures model the retired group-owned repository format.
func projectSourceReaders(client *db.Client, channel string) projectDB.SourceReaders {
	root := client.Collection("channels").Doc(channel)
	repos := &repoDB.Store{Client: client, ChannelID: root.ID, OrganizationVisible: (orgdb.Store{}).VisibleTo}
	check := func(tx *db.Transaction, id, owner, actor string) (bool, error) {
		if !strings.HasPrefix(owner, "C") {
			return repos.Writable(tx, id, owner, actor)
		}
		doc, err := tx.Get(root.Collection("repositories").Doc(id))
		if err != nil {
			return false, err
		}
		data := doc.Data()
		return data["id"] == id && data["ownerId"] == owner && data["status"] == "ACTIVE", nil
	}
	return projectDB.SourceReaders{RepositoryAccess: check, Issue: issuedb.ProjectReference, Discussion: discussiondb.ProjectReference, Object: objectdb.ProjectReference}
}
