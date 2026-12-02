package bootstrap

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	objectcomposition "github.com/963sup/line-mini-app-bot/internal/business/object/composition"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"github.com/google/uuid"
)

func TestPersonalTemplateAuthorization(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-personal-template-auth")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	accounts := identitycomposition.NewLINEAccounts(db, "123")
	subjects := map[string]string{
		"owner": "U" + strings.ReplaceAll(uuid.NewString(), "-", ""),
		"other": "U" + strings.ReplaceAll(uuid.NewString(), "-", ""),
	}
	ids := make(map[string]string, len(subjects))
	for token, subject := range subjects {
		ids[token], err = accounts.Resolve(ctx, subject)
		if err != nil {
			t.Fatal(err)
		}
	}
	verifier := &lineplatform.Verifier{ChannelID: "11", Client: &http.Client{Transport: miniAppRoundTrip(func(r *http.Request) (*http.Response, error) {
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		subject, ok := subjects[r.PostForm.Get("id_token")]
		if !ok {
			return &http.Response{StatusCode: http.StatusBadRequest, Body: http.NoBody}, nil
		}
		body := fmt.Sprintf(`{"iss":"https://access.line.me","aud":"11","sub":%q,"exp":%d}`, subject, time.Now().Add(time.Hour).Unix())
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	auth := identitycomposition.NewAuthenticator("11", "", verifier)
	auth.BindAccounts(accounts.Resolve, nil)
	var root *firestore.DocumentRef
	var mux *http.ServeMux
	newChannel := func() {
		root = db.Collection("channels").NewDoc()
		mux = http.NewServeMux()
		objectcomposition.Register(mux, objectcomposition.New(db, root.ID, objectcomposition.Dependencies{}), auth)
	}
	const endpoint = "/api/v1/object-templates"
	const initial = `{"name":"original","nodes":[{"id":"root","name":"root"}]}`
	call := func(t *testing.T, actor, method, path, key, body string, want int, output any) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if actor != "" {
			r.Header.Set("Authorization", "Bearer "+actor)
		}
		if key != "" {
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s for %q returned %d, want %d: %s", method, path, actor, w.Code, want, w.Body)
		}
		if output != nil && json.Unmarshal(w.Body.Bytes(), output) != nil {
			t.Fatalf("bad response: %s", w.Body)
		}
	}
	library := func(actor string) *firestore.DocumentRef {
		return root.Collection("personalObjectTemplateLibraries").Doc(firestorekey.JSONDigest(ids[actor]))
	}
	snapshot := func(t *testing.T, archived ...*firestore.DocumentRef) map[string]time.Time {
		t.Helper()
		versions := map[string]time.Time{}
		for actor := range subjects {
			for _, collection := range []string{"objectTemplates", "objectTemplateCreationReceipts"} {
				docs, err := library(actor).Collection(collection).Documents(ctx).GetAll()
				if err != nil {
					t.Fatal(err)
				}
				for _, doc := range docs {
					versions[doc.Ref.Path] = doc.UpdateTime
				}
			}
		}
		for _, ref := range archived {
			doc, err := ref.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			versions[ref.Path] = doc.UpdateTime
		}
		return versions
	}
	accountState := func(t *testing.T, state string) {
		t.Helper()
		if _, err := db.Collection("users").Doc(ids["owner"]).Update(ctx, []firestore.Update{{Path: "state", Value: state}}); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("create", func(t *testing.T) {
		newChannel()
		const key = "new-personal-template"
		var original publicapi.ObjectTemplate
		call(t, "owner", http.MethodPost, endpoint, key, initial, http.StatusOK, &original)
		var separate publicapi.ObjectTemplate
		call(t, "other", http.MethodPost, endpoint, key, initial, http.StatusOK, &separate)
		if original.CreatorId != ids["owner"] || separate.CreatorId != ids["other"] || original.Id == separate.Id || original.Version != 1 || separate.Version != 1 {
			t.Fatalf("unexpected creation scopes: %+v and %+v", original, separate)
		}
		before := snapshot(t)
		var replay publicapi.ObjectTemplate
		call(t, "owner", http.MethodPost, endpoint, key, initial, http.StatusOK, &replay)
		if replay.Id != original.Id || len(before) != 4 {
			t.Fatalf("unexpected creation replay: %+v", replay)
		}
		call(t, "owner", http.MethodPost, endpoint, key, strings.Replace(initial, "original", "changed", 1), http.StatusConflict, nil)
		call(t, "", http.MethodPost, endpoint, "anonymous-template", initial, http.StatusUnauthorized, nil)
		accountState(t, "disabled")
		call(t, "owner", http.MethodPost, endpoint, key, initial, http.StatusForbidden, nil)
		call(t, "owner", http.MethodPost, endpoint, "disabled-template", initial, http.StatusForbidden, nil)
		accountState(t, "active")
		if !maps.Equal(before, snapshot(t)) {
			t.Fatal("creation replay or denial changed the libraries")
		}
	})
	t.Run("revise", func(t *testing.T) {
		newChannel()
		var original publicapi.ObjectTemplate
		call(t, "owner", http.MethodPost, endpoint, "seed-personal-template", initial, http.StatusOK, &original)
		body := fmt.Sprintf(`{"name":"revised","templateId":%q,"baseVersion":1,"nodes":[{"id":"root","name":"root"}]}`, original.Id)
		const key = "revise-personal-template"
		var updated publicapi.ObjectTemplate
		call(t, "owner", http.MethodPost, endpoint, key, body, http.StatusOK, &updated)
		if updated.Id != original.Id || updated.Version != 2 || updated.Name != "revised" || !updated.CreatedAt.Equal(original.CreatedAt) {
			t.Fatalf("unexpected revision: %+v", updated)
		}
		archived := library("owner").Collection("objectTemplates").Doc(original.Id).Collection("versions").Doc("1").Collection("snapshots").Doc(original.Id)
		doc, err := archived.Get(ctx)
		if err != nil || doc.Data()["name"] != "original" {
			t.Fatalf("original revision was not preserved: %v", err)
		}
		before := snapshot(t, archived)
		var replay publicapi.ObjectTemplate
		call(t, "owner", http.MethodPost, endpoint, key, body, http.StatusOK, &replay)
		if replay.Id != updated.Id || replay.Version != updated.Version || len(before) != 4 {
			t.Fatalf("unexpected revision replay: %+v", replay)
		}
		call(t, "owner", http.MethodPost, endpoint, "stale-personal-template", body, http.StatusConflict, nil)
		call(t, "other", http.MethodPost, endpoint, key, body, http.StatusNotFound, nil)
		call(t, "", http.MethodPost, endpoint, key, body, http.StatusUnauthorized, nil)
		accountState(t, "disabled")
		call(t, "owner", http.MethodPost, endpoint, key, body, http.StatusForbidden, nil)
		accountState(t, "active")
		if !maps.Equal(before, snapshot(t, archived)) {
			t.Fatal("revision replay or denial changed the libraries")
		}
	})
	t.Run("list", func(t *testing.T) {
		newChannel()
		call(t, "other", http.MethodPost, endpoint, "other-list-fixture", initial, http.StatusOK, nil)
		for i := 0; i < 21; i++ {
			call(t, "owner", http.MethodPost, endpoint, fmt.Sprintf("list-fixture-template-%02d", i), initial, http.StatusOK, nil)
		}
		before := snapshot(t)
		var first, second, other publicapi.ObjectTemplatePage
		call(t, "owner", http.MethodGet, endpoint, "", "", http.StatusOK, &first)
		if len(first.Items) != 20 || first.NextCursor == "" {
			t.Fatalf("unexpected first page: %d items, cursor %q", len(first.Items), first.NextCursor)
		}
		continuation := endpoint + "?cursor=" + url.QueryEscape(first.NextCursor)
		call(t, "owner", http.MethodGet, continuation, "", "", http.StatusOK, &second)
		call(t, "other", http.MethodGet, endpoint, "", "", http.StatusOK, &other)
		if len(second.Items) != 1 || second.NextCursor != "" || len(other.Items) != 1 || other.Items[0].CreatorId != ids["other"] {
			t.Fatalf("unexpected scoped pages: %+v and %+v", second, other)
		}
		seen := map[string]bool{}
		for _, item := range append(first.Items, second.Items...) {
			if item.CreatorId != ids["owner"] || seen[item.Id] {
				t.Fatalf("foreign or repeated template: %+v", item)
			}
			seen[item.Id] = true
		}
		call(t, "other", http.MethodGet, continuation, "", "", http.StatusBadRequest, nil)
		call(t, "", http.MethodGet, endpoint, "", "", http.StatusUnauthorized, nil)
		accountState(t, "disabled")
		call(t, "owner", http.MethodGet, endpoint, "", "", http.StatusForbidden, nil)
		call(t, "owner", http.MethodGet, continuation, "", "", http.StatusForbidden, nil)
		accountState(t, "active")
		if !maps.Equal(before, snapshot(t)) {
			t.Fatal("list changed the libraries")
		}
	})
}
