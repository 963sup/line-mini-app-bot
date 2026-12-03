package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	discussioncomposition "github.com/963sup/line-mini-app-bot/internal/business/discussion/composition"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	browser "github.com/963sup/line-mini-app-bot/internal/transport/http/browser"
)

func seedRepositoryTestAccounts(t *testing.T, db *firestore.Client, actors ...string) {
	t.Helper()
	for _, actor := range actors {
		if _, err := db.Collection("users").Doc(actor).Set(t.Context(), map[string]string{"state": "active"}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOrganizationBasePermissionHTTPAuthorization(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-org-base-permission")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	channel := db.Collection("channels").NewDoc()
	const owner = "11111111-1111-4111-8111-111111111111"
	const member = "22222222-2222-4222-8222-222222222222"
	const outside = "33333333-3333-4333-8333-333333333333"
	const plainMember = "44444444-4444-4444-8444-444444444444"
	const personalRepo = "12345678123456781234567812345678"
	const orgRepo = "abcdefffabcdefffabcdefffabcdefff"
	accountState := func(actor, state string) {
		t.Helper()
		if _, err := db.Collection("users").Doc(actor).Set(ctx, map[string]string{"state": state}); err != nil {
			t.Fatal(err)
		}
	}
	seedRepositoryTestAccounts(t, db, owner, member, outside, plainMember)
	active := identitycomposition.ActiveAccountLookup(db)
	memberships := newMembershipStore(db, channel.ID, active)
	invitations := memberships.InvitationsWithCode(func(_, event string) string { return event })
	organizations := orgcomposition.New(db, channel.ID, orgcomposition.Dependencies{
		ActiveAccount: active, OpenOrganization: membershipdb.OpenOrganization, FormalRoster: membershipdb.OrganizationRoster,
		OrganizationMember: memberships.OrganizationMember, ParentIDs: membershipdb.ParentIDs,
	})
	org, err := organizations.Create(ctx, owner, "Base permission test")
	if err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{member, plainMember} {
		if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			return membershipdb.OpenOrganization(tx, channel, org, actor)
		}); err != nil {
			t.Fatal(err)
		}
	}
	repos := newRepositoryRuntime(db, channel.ID, repositoryDependencies(db, channel.ID, organizations))
	if err := repos.CreateRepository(ctx, owner, orgRepo, "Organization repository", "ORGANIZATION", org, "org-repo"); err != nil {
		t.Fatal(err)
	}
	if err := repos.CreateRepository(ctx, owner, personalRepo, "Personal repository", "USER", owner, "personal-repo"); err != nil {
		t.Fatal(err)
	}
	for target, role := range map[string]auth.RepositoryRole{member: auth.RoleModerate, outside: auth.RoleWrite} {
		if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, orgRepo, target, role); err != nil {
			t.Fatal(err)
		}
	}
	discussions := newDiscussions(nil, repos)
	muxes := map[string]*http.ServeMux{}
	for _, actor := range []string{owner, member, outside, plainMember} {
		mux := http.NewServeMux()
		orgcomposition.Register(mux, repositoryTestActor(actor), orgcomposition.ErrorResponses(), organizations)
		registerAudit(mux, repositoryTestActor(actor), db, channel.ID, organizations, memberships)
		repocomposition.Register(mux, repos.Repositories, repositoryTestActor(actor))
		discussioncomposition.Register(mux, discussions, repositoryTestActor(actor))
		membershipdb.RegisterHTTP(mux, repositoryTestActor(actor), memberships, invitations, nil)
		muxes[actor] = mux
	}
	send := func(actor, method, path, payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "base-permission-test")
		rec := httptest.NewRecorder()
		muxes[actor].ServeHTTP(rec, req)
		return rec
	}
	call := func(actor, method, path, payload string, status int) *httptest.ResponseRecorder {
		t.Helper()
		rec := send(actor, method, path, payload)
		if rec.Code != status {
			t.Fatalf("%s %s as %s: got %d, want %d. %s", method, path, actor, rec.Code, status, rec.Body)
		}
		return rec
	}
	setting := "/api/v1/organizations/" + org + "/base-permission"
	repositoryPath := "/api/v1/repositories/" + orgRepo
	change := func(actor string, role string, version, status int) *httptest.ResponseRecorder {
		t.Helper()
		return call(actor, "PUT", setting, fmt.Sprintf(`{"role":%q,"expectedVersion":%d}`, role, version), status)
	}
	checkState := func(rec *httptest.ResponseRecorder, role string, version int64) {
		t.Helper()
		var result publicapi.OrganizationBasePermission
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || string(result.Role) != role || result.Version != version {
			t.Fatalf("unexpected setting: %s (%v)", rec.Body, err)
		}
	}
	capabilities := func(actor string, labels, discussions, writes bool) {
		t.Helper()
		rec := call(actor, "GET", repositoryPath, "", 200)
		var result publicapi.Repository
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil ||
			result.CanManageLabels == nil || *result.CanManageLabels != labels ||
			result.CanParticipateInDiscussions == nil || *result.CanParticipateInDiscussions != discussions ||
			result.CanWriteContent == nil || *result.CanWriteContent != writes {
			t.Fatalf("unexpected granted actions for %s: %s (%v)", actor, rec.Body, err)
		}
	}
	checkState(call(owner, "GET", setting, "", 200), "none", 1)
	call(plainMember, "GET", repositoryPath, "", 404)
	change(member, "admin", 1, 404)
	change(outside, "admin", 1, 404)
	change(owner, "moderate", 1, 400)
	capabilities(member, true, false, false)
	thread := `{"title":"Member discussion","body":""}`
	call(member, "POST", repositoryPath+"/discussions", thread, 404)
	checkState(change(owner, "read", 1, 200), "read", 2)
	checkState(change(owner, "read", 1, 200), "read", 2)
	change(owner, "admin", 1, 409)
	capabilities(plainMember, false, true, false)
	capabilities(member, true, true, false)
	call(member, "POST", repositoryPath+"/discussions", thread, 200)
	capabilities(outside, true, true, true)
	call(plainMember, "GET", "/api/v1/repositories/"+personalRepo, "", 404)
	list := call(plainMember, "GET", "/api/v1/repositories", "", 200)
	if !strings.Contains(list.Body.String(), orgRepo) || strings.Contains(list.Body.String(), personalRepo) {
		t.Fatalf("unexpected repository candidates: %s", list.Body)
	}
	accountState(member, "disabled")
	call(member, "GET", repositoryPath, "", 404)
	accountState(member, "active")
	call(plainMember, "DELETE", "/api/v1/organizations/"+org+"/membership", "", 204)
	call(plainMember, "GET", repositoryPath, "", 404)
	checkState(change(owner, "none", 2, 200), "none", 3)
	capabilities(member, true, false, false)
	call(member, "POST", repositoryPath+"/discussions", thread, 404)
	capabilities(outside, true, true, true)

	topics, err := channel.Collection("repositories").Doc(orgRepo).Collection("discussions").Documents(ctx).GetAll()
	if err != nil || len(topics) != 1 {
		t.Fatalf("expected exactly one discussion from the three attempts, got %d (%v)", len(topics), err)
	}
	start := make(chan struct{})
	statuses := make(chan int, 2)
	for _, role := range []string{"read", "write"} {
		go func() {
			<-start
			response := send(owner, "PUT", setting, fmt.Sprintf(`{"role":%q,"expectedVersion":3}`, role))
			statuses <- response.Code
		}()
	}
	close(start)
	first, second := <-statuses, <-statuses
	if first > second {
		first, second = second, first
	}
	if first != 200 || second != 409 {
		t.Fatalf("competing changes produced %d and %d; want one commit and one conflict", first, second)
	}

	receipts, err := channel.Collection("organizations").Doc(org).Collection("basePermissionChanges").Documents(ctx).GetAll()
	if err != nil || len(receipts) != 3 {
		t.Fatalf("expected one audit fact for each committed change, got %d (%v)", len(receipts), err)
	}

	if out := os.Getenv("MINIAPP_BROWSER_EXPORT"); out != "" {
		t.Run("owner changes base permission in browser", func(t *testing.T) {
			t.Setenv("FRONTEND_DIR", out)
			if _, err := channel.Collection("organizations").Doc(org).Collection("auditPolicies").Doc("export").Set(ctx, map[string]any{"revision": 1, "approvedBy": "test-custodian", "legalBasis": "browser-test", "dataClass": "governance-audit", "exporters": []string{owner}, "downloadSeconds": 60, "retentionSeconds": 120}); err != nil {
				t.Fatal(err)
			}
			mux := muxes[owner]
			mux.HandleFunc("GET /api/v1/miniapp/config", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"liffId":"fixture"}`))
			})
			mux.HandleFunc("POST /api/v1/session", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"user":{"userId":%q,"displayName":"Fixture"},"csrfToken":%q,"expiresAt":%q}`,
					owner, strings.Repeat("c", 43), time.Now().UTC().Add(time.Hour).Format(time.RFC3339))
			})
			if err := browser.Register(mux); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewTLSServer(mux)
			defer server.Close()
			cmd := exec.CommandContext(t.Context(), "python3", "testdata/repository_base_permission_browser.py", server.URL, org)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, output)
			}
			checkState(call(owner, "GET", setting, "", 200), "admin", 5)
		})
	}
}
