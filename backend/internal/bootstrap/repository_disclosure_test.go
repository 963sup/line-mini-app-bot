package bootstrap

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	discussioncomposition "github.com/963sup/line-mini-app-bot/internal/business/discussion/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	issuecomposition "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
	milestonecomposition "github.com/963sup/line-mini-app-bot/internal/business/milestone/composition"
	"github.com/google/uuid"
)

// deliveryActor changes a fact between the query and the response's final credential check.
type deliveryActor struct {
	id             string
	checks         int
	beforeDelivery func()
}

func (a *deliveryActor) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	a.checks++
	if a.checks == 2 && a.beforeDelivery != nil {
		a.beforeDelivery()
	}
	return a.id, "", true
}

func TestIssueDisclosureBeforeDelivery(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-disclosure")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	author, reader := uuid.NewString(), uuid.NewString()
	seedRepositoryTestAccounts(t, db, author, reader)
	repoID := strings.ReplaceAll(uuid.NewString(), "-", "")
	repos := newRepositoryRuntime(db, root.ID, repositoryDependencies(db, root.ID, nil))
	if err := repos.CreateRepository(ctx, author, repoID, "Shared", "USER", author, "shared"); err != nil {
		t.Fatal(err)
	}
	doc := root.Collection("repositories").Doc(repoID)
	visibility := func(value string) {
		t.Helper()
		if _, err := doc.Update(ctx, []firestore.Update{{Path: "visibility", Value: value}}); err != nil {
			t.Fatal(err)
		}
	}
	profile := func(name string, visible bool) {
		t.Helper()
		_, err := db.Collection("users").Doc(author).Update(ctx, []firestore.Update{{Path: "profile", Value: map[string]any{"handle": "onsite", "displayName": name, "visible": visible, "revision": int64(1)}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	visibility("public")
	profile("Current", true)
	issues := newIssues(nil, nil, repos)
	item, err := issues.Create(ctx, author, repoID, "disclosure-issue", issue.Content{Title: "Protected after revocation"})
	if err != nil {
		t.Fatal(err)
	}
	actor := &deliveryActor{id: reader}
	mux := http.NewServeMux()
	issuecomposition.Register(mux, issues, actor)
	read := func(hook func(), want int) map[string]any {
		t.Helper()
		actor.checks, actor.beforeDelivery = 0, hook
		res := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/repositories/"+repoID+"/issues/"+item.ID, nil)
		mux.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("response: %d %s", res.Code, res.Body)
		}
		raw := res.Body.String()
		if strings.Contains(raw, author) || strings.Contains(raw, "assigneeId") || strings.Contains(raw, "creatorId") {
			t.Fatalf("exposed private identity: %s", raw)
		}
		if want != 200 && (strings.Contains(raw, "onsite") || strings.Contains(raw, item.Title)) {
			t.Fatalf("delivered stale data: %s", raw)
		}
		var data map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	byline, ok := read(nil, 200)["author"].(map[string]any)
	if !ok || len(byline) != 2 || byline["handle"] != "onsite" || byline["displayName"] != "Current" {
		t.Fatalf("unexpected byline: %+v", byline)
	}
	read(func() { profile("Current", false) }, 404)
	if _, ok := read(nil, 200)["author"]; ok {
		t.Fatal("withdrawn byline returned")
	}
	profile("Renamed", true)
	read(func() { visibility("private") }, 404)
	read(nil, 404)
	actor.id = author
	profile("Current", true)
	create := func(hook func(), want int) {
		t.Helper()
		actor.checks, actor.beforeDelivery = 0, hook
		res := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/repositories/"+repoID+"/issues", strings.NewReader(`{"title":"Committed once","body":"private body"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "disclosure-replay-key")
		mux.ServeHTTP(res, req)
		if res.Code != want || actor.checks != 2 || strings.Contains(res.Body.String(), "private body") != (want == 200) || want == 404 && !strings.Contains(res.Body.String(), `"retrySameRequest":true`) {
			t.Fatalf("write delivery checks=%d status=%d body=%s", actor.checks, res.Code, res.Body)
		}
	}
	create(func() { profile("Current", false) }, 404)
	create(nil, 200)
	records, err := doc.Collection("issues").Where("title", "==", "Committed once").Documents(ctx).GetAll()
	if err != nil || len(records) != 1 {
		t.Fatalf("expected one committed issue after replay: count=%d err=%v", len(records), err)
	}

}

func TestCollaborationWriteAttribution(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-write-attribution")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	channel := db.Collection("channels").NewDoc().ID
	author := uuid.NewString()
	seedRepositoryTestAccounts(t, db, author)
	rid := strings.ReplaceAll(uuid.NewString(), "-", "")
	repos := newRepositoryRuntime(db, channel, repositoryDependencies(db, channel, nil))
	if err := repos.CreateRepository(ctx, author, rid, "Field", "USER", author, "field"); err != nil {
		t.Fatal(err)
	}
	profile := func(t *testing.T, name string, visible bool) {
		t.Helper()
		_, err := db.Collection("users").Doc(author).Update(ctx, []firestore.Update{{Path: "profile", Value: map[string]any{"handle": "field-worker", "displayName": name, "visible": visible, "revision": int64(1)}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	actor := &deliveryActor{id: author}
	mux := http.NewServeMux()
	labels, milestones := newRepositoryContentStores(repos)
	issuecomposition.Register(mux, newIssues(labels, milestones, repos), actor)
	discussioncomposition.Register(mux, newDiscussions(labels, repos), actor)
	milestonecomposition.Register(mux, milestones, actor)
	registerWiki(mux, actor, repos)
	call := func(t *testing.T, method, path, body string, status int, hook func()) map[string]any {
		t.Helper()
		actor.checks, actor.beforeDelivery = 0, hook
		req := httptest.NewRequestWithContext(ctx, method, "/api/v1/repositories/"+rid+"/"+path, strings.NewReader(body))
		if method != "GET" {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", fmt.Sprintf("byline-%x", sha256.Sum256([]byte(path+body))))
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != status || strings.Contains(res.Body.String(), author) {
			t.Fatalf("%s %s: %d %s", method, path, res.Code, res.Body)
		}
		var data map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, kind := range []string{"issues", "discussions", "comments", "milestones", "wiki-pages"} {
		t.Run(kind, func(t *testing.T) {
			path := kind
			create := map[string]any{"title": "Field task", "body": "Notes"}
			patch := map[string]any{"title": "Field task", "body": "Updated"}
			if kind == "comments" {
				thread := call(t, "POST", "discussions", `{"title":"Comment thread","body":"Test"}`, 200, nil)
				path = "discussions/" + thread["id"].(string) + "/comments"
				delete(create, "title")
				delete(patch, "title")
			}
			if kind == "issues" || kind == "milestones" {
				patch["state"] = "open"
			}
			if kind == "milestones" {
				create["dueDate"] = ""
				patch["dueDate"] = ""
			}
			encode := func(body map[string]any) string {
				raw, err := json.Marshal(body)
				if err != nil {
					t.Fatal(err)
				}
				return string(raw)
			}
			verify := func(record map[string]any, name string) {
				t.Helper()
				want := map[string]any{"handle": "field-worker", "displayName": name}
				if !reflect.DeepEqual(record["author"], want) {
					t.Fatalf("wrong byline: %+v", record)
				}
			}
			profile(t, "Original", true)
			created := call(t, "POST", path, encode(create), 200, nil)
			verify(created, "Original")
			id := created["id"].(string)
			detail := path + "/" + id
			read := func() map[string]any {
				if kind == "comments" {
					return call(t, "GET", path, "", 200, nil)["items"].([]any)[0].(map[string]any)
				}
				return call(t, "GET", detail, "", 200, nil)
			}
			verify(read(), "Original")
			profile(t, "Renamed", true)
			verify(call(t, "POST", path, encode(create), 200, nil), "Renamed")
			patch["expectedVersion"] = 1
			result := call(t, "PATCH", detail, encode(patch), 200, nil)
			verify(result, "Renamed")
			if !reflect.DeepEqual(result, read()) {
				t.Fatal("update and read returned different projections")
			}
			patch["expectedVersion"] = 2
			patch["body"] = "Committed once"
			denied := call(t, "PATCH", detail, encode(patch), 404, func() { profile(t, "Renamed", false) })
			if denied["error"] == nil || len(denied) != 1 {
				t.Fatal(denied)
			}
			result = read()
			if _, ok := result["author"]; ok || result["body"] != "Committed once" || fmt.Sprint(result["version"]) != "3" {
				t.Fatal(result)
			}
		})
	}
}
