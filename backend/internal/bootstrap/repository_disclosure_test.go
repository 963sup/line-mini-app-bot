package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	issuecomposition "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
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
