package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/browser"
	"github.com/google/uuid"
)

func TestRepositoryTeamGrantAuthorization(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-repository-team-grants")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	owner, maintainer, foreign := uuid.NewString(), uuid.NewString(), uuid.NewString()
	seedRepositoryTestAccounts(t, db, owner, maintainer, foreign)
	active := identitycomposition.ActiveAccountLookup(db)
	members := newMembershipStore(db, root.ID, active)
	organizations := orgcomposition.New(db, root.ID, orgcomposition.Dependencies{ActiveAccount: active,
		OpenOrganization: membershipdb.OpenOrganization, FormalRoster: membershipdb.OrganizationRoster,
		OrganizationMember: members.OrganizationMember, ParentIDs: membershipdb.ParentIDs,
	})
	createOrg := func(actor string) string {
		t.Helper()
		id, err := organizations.Create(ctx, actor, "Organization")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	org, otherOrg := createOrg(owner), createOrg(foreign)
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return membershipdb.OpenOrganization(tx, root, org, maintainer)
	}); err != nil {
		t.Fatal(err)
	}
	createTeam := func(organization, creator, manager string) string {
		t.Helper()
		id := uuid.NewString()
		err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			if err := members.OpenTeamMembership(tx, root, id, "organization", organization, creator, manager); err != nil {
				return err
			}
			return tx.Create(root.Collection("teams").Doc(id), map[string]any{"managementScope": "organization", "managementId": organization, "status": "ACTIVE"})
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	parent, child := createTeam(org, owner, owner), createTeam(org, owner, maintainer)
	foreignTeam := createTeam(otherOrg, foreign, foreign)
	repos := newRepositoryRuntime(db, root.ID, repositoryDependencies(db, root.ID, organizations))
	const id = "cb523164a1b74d2fa00c1d8829b7d006"
	if err := repos.CreateRepository(ctx, owner, id, "Team access", "ORGANIZATION", org, "team-access"); err != nil {
		t.Fatal(err)
	}
	members.BindRepositoryInvitations(repos.RepositoryInvitationAuthority, repos.AcceptRepositoryInvitation, repos.HasAcceptedRepositoryInvitation)
	invitations := members.Invitations("test-secret")
	teams := teamcomposition.New(db, root.ID, teamcomposition.Dependencies{OrganizationOwner: organizations.FormalOwners})
	send := func(actor, method, path, body, key string) *httptest.ResponseRecorder {
		t.Helper()
		mux := http.NewServeMux()
		repocomposition.Register(mux, repos.Repositories, repositoryTestActor(actor))
		membershipdb.RegisterHTTP(mux, repositoryTestActor(actor), members, invitations, nil)
		teamcomposition.Register(mux, repositoryTestActor(actor), nil, teams, nil)
		orgcomposition.Register(mux, repositoryTestActor(actor), orgcomposition.ErrorResponses(), organizations)
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	call := func(actor, method, path, body, key string, expected int) string {
		t.Helper()
		rec := send(actor, method, path, body, key)
		if rec.Code != expected {
			t.Fatalf("%s %s: %d %s, want %d", method, path, rec.Code, rec.Body, expected)
		}
		if path == "/api/v1/repositories" && !strings.Contains(rec.Body.String(), id) {
			t.Fatalf("team-granted repository missing from list: %s", rec.Body)
		}
		return rec.Body.String()
	}
	grant := func(actor, team, role, key string, expected int) {
		t.Helper()
		path := "/api/v1/repositories/" + id + "/team-grants/" + team
		if role == "" {
			call(actor, http.MethodDelete, path, "", key, expected)
		} else {
			call(actor, http.MethodPut, path, `{"role":"`+role+`"}`, key, expected)
		}
	}
	permission := func(action auth.RepositoryPermission, expected bool) {
		t.Helper()
		err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			allowed, err := repos.AllowsRepository(tx, id, org, maintainer, action)
			if err == nil && allowed != expected {
				t.Errorf("action %v allowed = %v, want %v", action, allowed, expected)
			}
			return err
		}, firestore.ReadOnly)
		if err != nil {
			t.Fatal(err)
		}
	}
	parentPath := "/api/v1/teams/" + child + "/parent"
	call(owner, http.MethodPut, parentPath, `{"parentTeamId":"`+parent+`"}`, "", 204)
	key := uuid.NewString()
	grant(owner, parent, "moderate", key, 204)
	grant(owner, parent, "moderate", key, 204)
	grant(owner, parent, "admin", key, 409)
	grant(owner, foreignTeam, "admin", uuid.NewString(), 404)
	grant(maintainer, child, "admin", uuid.NewString(), 404)
	grant(maintainer, child, "", uuid.NewString(), 404)
	grant(maintainer, parent, "", uuid.NewString(), 404)
	permission(auth.ManageMilestones, true)
	permission(auth.ParticipateInDiscussions, false)
	call(maintainer, http.MethodGet, "/api/v1/repositories", "", "", 200)

	adminPath := "/api/v1/repositories/" + id + "/team-grants"
	call(maintainer, http.MethodGet, adminPath, "", "", 404)
	if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, id, foreign, auth.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	options := call(foreign, http.MethodGet, adminPath, "", "", 200)
	if !strings.Contains(options, parent) || !strings.Contains(options, child) ||
		strings.Contains(options, foreignTeam) || !strings.Contains(options, `"role":"moderate"`) {
		t.Fatalf("repository admin options: %s", options)
	}
	teamPath := "/api/v1/teams/" + child + "/repositories"
	inherited := call(maintainer, http.MethodGet, teamPath, "", "", 200)
	if !strings.Contains(inherited, `"inherited":true`) || !strings.Contains(inherited, parent) || strings.Contains(inherited, `"canRemove":true`) {
		t.Fatalf("inherited repository projection: %s", inherited)
	}
	call(foreign, http.MethodGet, teamPath, "", "", 404)
	grant(owner, child, "read", uuid.NewString(), 204)
	mixed := call(maintainer, http.MethodGet, teamPath, "", "", 200)
	if !strings.Contains(mixed, `"inherited":false`) || !strings.Contains(mixed, `"inherited":true`) || !strings.Contains(mixed, `"canRemove":true`) {
		t.Fatalf("combined repository projection: %s", mixed)
	}
	permission(auth.ManageMilestones, true)
	permission(auth.ParticipateInDiscussions, true)
	removalKey := uuid.NewString()
	grant(maintainer, child, "", removalKey, 204)
	grant(maintainer, child, "", removalKey, 204)
	grant(maintainer, child, "", uuid.NewString(), 404)
	permission(auth.ManageMilestones, true)
	permission(auth.ParticipateInDiscussions, false)
	setting := "/api/v1/organizations/" + org + "/base-permission"
	call(owner, http.MethodPut, setting, `{"role":"read","expectedVersion":1}`, "", 200)
	permission(auth.ManageMilestones, true)
	permission(auth.ParticipateInDiscussions, true)
	call(owner, http.MethodPut, setting, `{"role":"none","expectedVersion":2}`, "", 200)
	permission(auth.ParticipateInDiscussions, false)

	if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, id, maintainer, auth.RoleWrite); err != nil {
		t.Fatal(err)
	}
	call(owner, http.MethodDelete, parentPath, "", "", 204)
	permission(auth.WriteRepositoryContent, true)
	if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, id, maintainer, ""); err != nil {
		t.Fatal(err)
	}
	permission(auth.ViewRepository, false)
	call(owner, http.MethodPut, parentPath, `{"parentTeamId":"`+parent+`"}`, "", 204)
	permission(auth.ViewRepository, true)
	if _, err := root.Collection("teams").Doc(parent).Update(ctx, []firestore.Update{{Path: "disabled", Value: true}}); err != nil {
		t.Fatal(err)
	}
	permission(auth.ViewRepository, false)

	rows, err := root.Collection("repositories").Doc(id).Collection("teamGrantChanges").Documents(ctx).GetAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("team-grant receipts = %d; err = %v", len(rows), err)
	}
	t.Run("concurrent reuse of a request key writes one grant and one receipt", func(t *testing.T) {
		key := uuid.NewString()
		path := adminPath + "/" + child
		start, done := make(chan struct{}), make(chan int, 2)
		for _, role := range []string{"read", "triage"} {
			go func() {
				<-start
				done <- send(owner, http.MethodPut, path, `{"role":"`+role+`"}`, key).Code
			}()
		}
		close(start)
		codes := []int{<-done, <-done}
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusConflict}) {
			t.Fatalf("concurrent statuses: %v", codes)
		}
		ref := root.Collection("repositories").Doc(id)
		receipt, err := ref.Collection("teamGrantChanges").Doc(key).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		grant, err := ref.Collection("teamGrants").Doc(child).Get(ctx)
		if err != nil || grant.Data()["role"] != receipt.Data()["role"] {
			t.Fatalf("grant and receipt must agree: %v", err)
		}
	})

	if out := os.Getenv("MINIAPP_BROWSER_EXPORT"); out != "" {
		t.Run("repository admin edits a team grant in Chromium", func(t *testing.T) {
			t.Setenv("FRONTEND_DIR", out)
			mux := http.NewServeMux()
			repocomposition.Register(mux, repos.Repositories, repositoryTestActor(owner))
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
			cmd := exec.CommandContext(t.Context(), "python3", "testdata/repository_team_grants_browser.py", server.URL, id, child)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, output)
			}
			permission(auth.WriteRepositoryContent, true)
		})
	}
	t.Run("delegated invitations revalidate team ancestry and base revisions", func(t *testing.T) {
		target := uuid.NewString()
		seedRepositoryTestAccounts(t, db, target)
		handle := "outside-" + strings.ReplaceAll(target, "-", "")[:12]
		if _, err := db.Collection("profileHandles").Doc(handle).Set(ctx, map[string]any{"userId": target}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Collection("users").Doc(target).Update(ctx, []firestore.Update{{Path: "profile", Value: map[string]any{"handle": handle, "visible": true, "displayName": "Outside", "revision": 1}}}); err != nil {
			t.Fatal(err)
		}
		issue := func() string {
			return call(maintainer, "POST", "/api/v1/repositories/"+id+"/invitations", fmt.Sprintf(`{"handle":%q,"role":"read"}`, handle), uuid.NewString(), 200)
		}
		accept := func(code string, want int) {
			call(target, "POST", "/api/v1/invitations/accept", code, uuid.NewString(), want)
		}
		liveParent := createTeam(org, owner, owner)
		link := func() { call(owner, "PUT", parentPath, `{"parentTeamId":"`+liveParent+`"}`, "", 204) }
		link()
		grant(owner, liveParent, "admin", uuid.NewString(), 204)
		stale := issue()
		call(owner, "DELETE", parentPath, "", "", 204)
		link()
		accept(stale, 404)
		grant(owner, liveParent, "", uuid.NewString(), 204)
		call(owner, "PUT", setting, `{"role":"admin","expectedVersion":3}`, "", 200)
		stale = issue()
		call(owner, "PUT", setting, `{"role":"none","expectedVersion":4}`, "", 200)
		call(owner, "PUT", setting, `{"role":"admin","expectedVersion":5}`, "", 200)
		accept(stale, 404)
		call(target, "GET", "/api/v1/repositories/"+id, "", "", 404)
		accept(issue(), 204)
		call(target, "GET", "/api/v1/repositories/"+id, "", "", 200)
	})
}
