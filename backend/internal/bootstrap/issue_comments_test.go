package bootstrap

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	identity "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	issue "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
	membership "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	organization "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	repository "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	"github.com/google/uuid"
)

func TestIssueCommenterAssignmentHTTP(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-issue-commenter")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	channel := db.Collection("channels").NewDoc().ID
	owner, reader := uuid.NewString(), uuid.NewString()
	seedRepositoryTestAccounts(t, db, owner, reader)
	active := identity.ActiveAccountLookup(db)
	members := newMembershipStore(db, channel, active)
	orgs := organization.New(db, channel, organization.Dependencies{ActiveAccount: active, OpenOrganization: membership.OpenOrganization, OrganizationMember: members.OrganizationMember, FormalRoster: membership.OrganizationRoster, ParentIDs: membership.ParentIDs})
	org, err := orgs.Create(ctx, owner, "Site team")
	if err != nil {
		t.Fatal(err)
	}
	repos := newRepositoryRuntime(db, channel, repositoryDependencies(db, channel, orgs))
	rid := strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := repos.CreateRepository(ctx, owner, rid, "Site", "ORGANIZATION", org, "site"); err != nil {
		t.Fatal(err)
	}
	grant := func(role auth.RepositoryRole) {
		t.Helper()
		if err := repository.SeedTestCollaboration(t, ctx, db, channel, rid, reader, role); err != nil {
			t.Fatal(err)
		}
	}
	grant(auth.RoleRead)
	labels, milestones := newRepositoryContentStores(repos)
	service := newIssues(labels, milestones, repos)
	call := func(actor, method, path, body, key string, status int) []byte {
		t.Helper()
		mux := http.NewServeMux()
		issue.Register(mux, service, repositoryTestActor(actor))
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, res.Code, status, res.Body)
		}
		return res.Body.Bytes()
	}
	collection := "/api/v1/repositories/" + rid + "/issues"
	create := func() string {
		t.Helper()
		b := call(owner, "POST", collection, `{"title":"Work","body":""}`, uuid.NewString(), 200)
		var item struct{ ID string }
		if err := json.Unmarshal(b, &item); err != nil || item.ID == "" {
			t.Fatalf("create response %s: %v", b, err)
		}
		return collection + "/" + item.ID
	}
	first, second := create(), create()
	assign := func(path string, status int) {
		t.Helper()
		b := call(owner, "PATCH", path, fmt.Sprintf(`{"title":"Work","body":"","state":"open","expectedVersion":1,"assigneeIds":[%q]}`, reader), "", status)
		if status == 200 {
			var item struct{ AssigneeIDs []string }
			if err := json.Unmarshal(b, &item); err != nil || !slices.Equal(item.AssigneeIDs, []string{reader}) {
				t.Fatalf("assignment response %s: %v", b, err)
			}
		}
	}
	assign(first, 404)
	type comment struct{ ID, Body string }
	key := uuid.NewString()
	body := `{"body":"I can help"}`
	var original comment
	for i := range 2 {
		b := call(reader, "POST", first+"/comments", body, key, 200)
		var got comment
		if err := json.Unmarshal(b, &got); err != nil || got.ID == "" || got.Body != "I can help" {
			t.Fatalf("comment response %s: %v", b, err)
		}
		if i == 1 && got != original {
			t.Fatalf("retry returned %+v, first %+v", got, original)
		}
		original = got
	}
	call(reader, "POST", first+"/comments", `{"body":"different payload"}`, key, 409)
	list := func(path string) []comment {
		t.Helper()
		b := call(reader, "GET", path+"/comments", "", "", 200)
		var page struct{ Items []comment }
		if err := json.Unmarshal(b, &page); err != nil || page.Items == nil {
			t.Fatalf("list response %s: %v", b, err)
		}
		return page.Items
	}
	if got := list(first); !slices.Equal(got, []comment{original}) {
		t.Fatalf("issue comments %+v", got)
	}
	if got := list(second); len(got) != 0 {
		t.Fatalf("sibling issue comments %+v", got)
	}
	assign(second, 404)
	assign(first, 200)
	// A stale client retry still has to pass current authorization.
	grant("")
	call(reader, "GET", first+"/comments", "", "", 404)
	call(reader, "POST", first+"/comments", body, key, 404)
	b := call(owner, "GET", first, "", "", 200)
	var item struct{ AssigneeIDs []string }
	if err := json.Unmarshal(b, &item); err != nil || item.AssigneeIDs == nil || len(item.AssigneeIDs) != 0 {
		t.Fatalf("assignment after read revocation %s: %v", b, err)
	}

	repo := db.Collection("channels").Doc(channel).Collection("repositories").Doc(rid)
	if _, err := repo.Update(ctx, []firestore.Update{{Path: "visibility", Value: "public"}}); err != nil {
		t.Fatal(err)
	}
	public := call("", "GET", first+"/comments", "", "", 200)
	if !strings.Contains(string(public), original.ID) || strings.Contains(string(public), reader) {
		t.Fatalf("unexpected public projection: %s", public)
	}
	call(reader, "POST", first+"/comments", body, uuid.NewString(), 404)
	grant(auth.RoleRead)
	if _, err := repo.Update(ctx, []firestore.Update{{Path: "status", Value: "ARCHIVED"}, {Path: "archiveReason", Value: "finished"}}); err != nil {
		t.Fatal(err)
	}
	call(reader, "POST", first+"/comments", body, uuid.NewString(), 404)
	if got := list(first); !slices.Equal(got, []comment{original}) {
		t.Fatalf("a denied write changed archived issue comments: %+v", got)
	}
}
