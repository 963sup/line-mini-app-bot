package wikihttp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	authdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization"

	membershiptest "github.com/963sup/line-mini-app-bot/internal/business/internal/testfixture"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"

	wikidb "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/adapter/firestore"
	wikihttp "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/adapter/http"
	wikiapp "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/application"
	wikimodel "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/domain"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type actorAuth struct{ actor string }

func (a *actorAuth) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	return a.actor, a.actor, true
}

func TestWikiMembershipAndRevisions(t *testing.T) {
	host := os.Getenv("FIRESTORE_EMULATOR_HOST")
	if host == "" {
		t.Skip("requires loopback emulator")
	}
	hostname, _, err := net.SplitHostPort(host)
	if err != nil || !net.ParseIP(hostname).IsLoopback() {
		t.Fatal("requires loopback emulator")
	}
	ctx := context.Background()
	client, err := firestore.NewClient(ctx, "wiki-local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	const wikiWriter = "11111111-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const wikiOwner = "22222222-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	channel := client.Collection("channels").NewDoc()
	organizations := orgcomposition.New(client, channel.ID, orgcomposition.Dependencies{OrganizationMember: (membershipdb.New(nil, "", membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope})).OrganizationMember, OpenOrganization: membershipdb.OpenOrganization, ParentIDs: membershipdb.ParentIDs})
	store := repocomposition.New(client, channel.ID, repocomposition.Dependencies{FormalOwners: organizations.FormalOwners})
	rid := strings.Repeat("a", 32)
	scope := channel.Collection("repositories").Doc(rid)
	_, err = scope.Set(ctx, map[string]any{"id": rid, "slug": "fixture-" + rid, "visibility": "private", "ownerType": "ORGANIZATION", "ownerId": "11111111-1111-4111-8111-111111111111", "version": 1, "status": "ACTIVE"})
	if err != nil {
		t.Fatal(err)
	}
	org := channel.Collection("organizations").Doc("11111111-1111-4111-8111-111111111111")
	if _, err := membershiptest.Organization(ctx, org, wikiOwner, wikiWriter); err != nil {
		t.Fatal(err)
	}
	if err := repocomposition.SeedTestCollaboration(t, ctx, client, channel.ID, rid, wikiWriter, "write"); err != nil {
		t.Fatal(err)
	}
	auth := &actorAuth{wikiWriter}
	mux := http.NewServeMux()
	wikiStore := &wikidb.Store{Client: client, ChannelID: channel.ID, AllowsRepository: store.AllowsRepository}
	wikihttp.Register(mux, &wikiapp.Service{Repositories: store, Store: wikiStore}, auth)
	request := func(method, path, body, key string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1/repositories/"+rid+"/wiki-pages"+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	call := func(method, path, body, key string, want int) []byte {
		t.Helper()
		w := request(method, path, body, key)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	first := `{"title":"Pump","body":"initial"}`
	key := "create-original-0001"
	var p publicapi.WikiPage
	if err = json.Unmarshal(call("POST", "", first, key, 200), &p); err != nil {
		t.Fatal(err)
	}
	path := "/" + p.Id
	auth.actor = wikiOwner
	edit := `{"title":"Pump SOP","body":"revised","expectedVersion":1}`
	call("PATCH", path, edit, "", 200)
	for _, tc := range []struct {
		body []byte
		want publicapi.APIErrorErrorConflictReason
	}{
		{call("PATCH", path, edit, "", 409), publicapi.StaleVersion},
		{call("POST", "", `{"title":"pump sop","body":"duplicate"}`, "second-creation-key", 409), publicapi.DuplicateTitle},
	} {
		var result publicapi.APIError
		if err := json.Unmarshal(tc.body, &result); err != nil || result.Error.Code != "conflict" || result.Error.ConflictReason == nil || *result.Error.ConflictReason != tc.want {
			t.Fatalf("want conflict %s, got %s", tc.want, tc.body)
		}
	}
	auth.actor = wikiWriter
	if err = json.Unmarshal(call("POST", "", first, key, 200), &p); err != nil || p.Version != 2 || "/"+p.Id != path {
		t.Fatal(p, err)
	}
	var history publicapi.WikiHistory
	if err = json.Unmarshal(call("GET", path+"/revisions", "", "", 200), &history); err != nil || len(history.Items) != 2 || history.Items[0].Author != nil || history.Items[1].Body != "initial" {
		t.Fatal(history, err)
	}
	call("GET", path, "", "", 200)
	call("GET", "", "", "", 200)
	t.Run("concurrent title reservation", func(t *testing.T) {
		start := make(chan struct{})
		results := make(chan int, 2)
		for _, key := range []string{"race-creation-key-one", "race-creation-key-two"} {
			go func() {
				<-start
				results <- request("POST", "", `{"title":"Concurrent","body":"test"}`, key).Code
			}()
		}
		close(start)
		first, second := <-results, <-results
		if min(first, second) != http.StatusOK || max(first, second) != http.StatusConflict {
			t.Fatalf("concurrent responses = %d, %d", first, second)
		}
	})

	t.Run("legacy document and failed revision commit", func(t *testing.T) {
		id := strings.Repeat("c", 32)
		doc := scope.Collection("wikiPages").Doc(id)
		legacy := map[string]any{
			"id": id, "title": "Legacy", "body": "stored body", "authorId": wikiOwner,
			"version": int64(1), "updatedAt": time.Unix(1700000000, 0).UTC(),
		}
		if _, err := doc.Set(ctx, legacy); err != nil {
			t.Fatal(err)
		}
		titleIndex := scope.Collection("wikiTitles").Doc(firestorekey.Encode("legacy"))
		if _, err := titleIndex.Set(ctx, map[string]any{"pageId": id}); err != nil {
			t.Fatal(err)
		}
		legacyPath := "/" + id
		var page publicapi.WikiPage
		if err := json.Unmarshal(call("GET", legacyPath, "", "", 200), &page); err != nil ||
			page.Id != id || page.Title != "Legacy" || page.Body != "stored body" || page.Author != nil || page.Version != 1 {
			t.Fatalf("legacy page = %+v, %v", page, err)
		}
		// Force the final revision Create to fail after the page and title writes are queued.
		revision := doc.Collection("revisions").Doc("0000000000000002")
		if _, err := revision.Set(ctx, map[string]any{"sentinel": true}); err != nil {
			t.Fatal(err)
		}
		response := request("PATCH", legacyPath, `{"title":"Rollback title","body":"new","expectedVersion":1}`, "")
		if response.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected failed commit, got %d: %s", response.Code, response.Body)
		}
		if err := json.Unmarshal(call("GET", legacyPath, "", "", 200), &page); err != nil ||
			page.Title != "Legacy" || page.Body != "stored body" || page.Version != 1 {
			t.Fatalf("page changed after failed commit: %+v, %v", page, err)
		}
		snapshot, err := revision.Get(ctx)
		if err != nil || snapshot.Data()["sentinel"] != true {
			t.Fatalf("existing revision changed: %v", err)
		}
		call("POST", "", `{"title":"Legacy","body":"reserved"}`, "legacy-duplicate-key", 409)
		call("POST", "", `{"title":"Rollback title","body":"available"}`, "rollback-creation-key", 200)
	})

	// The same title in a different repository is independent.
	beforePage := call("GET", path, "", "", 200)
	beforeHistory := call("GET", path+"/revisions", "", "", 200)
	original := rid
	rid = strings.Repeat("b", 32)
	_, err = channel.Collection("repositories").Doc(rid).Set(ctx, map[string]any{"id": rid, "slug": "fixture-" + rid, "visibility": "private", "ownerType": "ORGANIZATION", "ownerId": "11111111-1111-4111-8111-111111111111", "version": 1, "status": "ACTIVE"})
	if err != nil {
		t.Fatal(err)
	}
	call("POST", "", `{"title":"Pump SOP","body":"second repository"}`, "other-repository-key", 404)
	if err := repocomposition.SeedTestCollaboration(t, ctx, client, channel.ID, rid, wikiWriter, "write"); err != nil {
		t.Fatal(err)
	}
	call("POST", "", `{"title":"Pump SOP","body":"second repository"}`, "other-repository-key", 200)
	call("GET", path, "", "", 404)
	call("GET", path+"/revisions", "", "", 404)
	var other struct{ Items []publicapi.WikiPage }
	if err := json.Unmarshal(call("GET", "", "", "", 200), &other); err != nil || len(other.Items) != 1 || other.Items[0].Id == p.Id {
		t.Fatalf("other repository listing = %+v, %v", other, err)
	}
	call("PATCH", path, `{"title":"Cross repository","body":"attempt","expectedVersion":2}`, "", 404)
	rid = original
	if !bytes.Equal(beforePage, call("GET", path, "", "", 200)) || !bytes.Equal(beforeHistory, call("GET", path+"/revisions", "", "", 200)) {
		t.Fatal("other repository writes changed the original page or revisions")
	}
	for _, role := range []authdomain.RepositoryRole{authdomain.RoleRead, authdomain.RoleTriage, authdomain.RoleModerate, authdomain.RoleWrite, authdomain.RoleMaintain, authdomain.RoleAdmin} {
		t.Run(string(role), func(t *testing.T) {
			if err := repocomposition.SeedTestCollaboration(t, ctx, client, channel.ID, rid, wikiWriter, role); err != nil {
				t.Fatal(err)
			}
			for _, resource := range []string{"", path, path + "/revisions"} {
				call("GET", resource, "", "", 200)
			}
			want := http.StatusNotFound
			if role == authdomain.RoleWrite || role == authdomain.RoleMaintain || role == authdomain.RoleAdmin {
				want = http.StatusOK
			}
			body := fmt.Sprintf(`{"title":"Role %s","body":"seed"}`, role)
			call("POST", "", body, "wiki-role-create-"+string(role), want)
			if want == http.StatusNotFound {
				deniedPage := scope.Collection("wikiPages").Doc(firestorekey.Encode("wiki", wikiWriter, "wiki-role-create-"+string(role))[:32])
				for _, ref := range []*firestore.DocumentRef{deniedPage, deniedPage.Collection("revisions").Doc("0000000000000001"), scope.Collection("wikiTitles").Doc(firestorekey.Encode("role " + string(role)))} {
					if _, err := ref.Get(ctx); status.Code(err) != codes.NotFound {
						t.Fatalf("denied creation left %s: %v", ref.Path, err)
					}
				}
			}

			var before publicapi.WikiPage
			if err := json.Unmarshal(call("GET", path, "", "", 200), &before); err != nil {
				t.Fatal(err)
			}
			patch := fmt.Sprintf(`{"title":"Pump SOP","body":"%s","expectedVersion":%d}`, role, before.Version)
			call("PATCH", path, patch, "", want)
			var after publicapi.WikiPage
			if err := json.Unmarshal(call("GET", path, "", "", 200), &after); err != nil {
				t.Fatal(err)
			}
			if want == http.StatusNotFound && after != before {
				t.Fatal("denied update changed page")
			}
			if want == http.StatusOK && (after.Version != before.Version+1 || after.Body != string(role)) {
				t.Fatal("authorized revision missing")
			}

		})
	}

	beforePage = call("GET", path, "", "", 200)
	beforeHistory = call("GET", path+"/revisions", "", "", 200)
	var latest publicapi.WikiPage
	if err := json.Unmarshal(beforePage, &latest); err != nil {
		t.Fatal(err)
	}
	pendingEdit := fmt.Sprintf(`{"title":"Pending edit","body":"pending","expectedVersion":%d}`, latest.Version)
	if err := repocomposition.SeedTestCollaboration(t, ctx, client, channel.ID, rid, wikiWriter, ""); err != nil {
		t.Fatal(err)
	}
	call("GET", "", "", "", 404)
	stale := repository.ContentScope{ID: rid, OwnerID: org.ID}
	if _, err := wikiStore.GetWiki(ctx, stale, wikiWriter, p.Id); !errors.Is(err, wikimodel.ErrNotFound) {
		t.Fatalf("page read with revoked scope: %v", err)
	}
	for _, pageID := range []string{"", p.Id} {
		if _, _, err := wikiStore.ListWiki(ctx, stale, wikiWriter, pageID, ""); !errors.Is(err, wikimodel.ErrNotFound) {
			t.Fatalf("list with revoked scope and page %q: %v", pageID, err)
		}
	}
	call("GET", path, "", "", 404)
	call("GET", path+"/revisions", "", "", 404)
	call("POST", "", first, key, 404)
	call("PATCH", path, pendingEdit, "", 404)
	auth.actor = wikiOwner
	if !bytes.Equal(beforePage, call("GET", path, "", "", 200)) || !bytes.Equal(beforeHistory, call("GET", path+"/revisions", "", "", 200)) {
		t.Fatal("revoked writes changed page or revisions")
	}
	if err := repocomposition.SeedTestCollaboration(t, ctx, client, channel.ID, rid, wikiWriter, "write"); err != nil {
		t.Fatal(err)
	}
	auth.actor = wikiWriter
	call("PATCH", path, pendingEdit, "", 200)
}
