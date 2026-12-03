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
	enterprisecontract "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	enterprisecomposition "github.com/963sup/line-mini-app-bot/internal/business/enterprise/composition"
	explorecomposition "github.com/963sup/line-mini-app-bot/internal/business/explore/composition"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	issuecomposition "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
	labelcomposition "github.com/963sup/line-mini-app-bot/internal/business/label/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	milestonecomposition "github.com/963sup/line-mini-app-bot/internal/business/milestone/composition"
	objectcomposition "github.com/963sup/line-mini-app-bot/internal/business/object/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	searchcomposition "github.com/963sup/line-mini-app-bot/internal/business/search/composition"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/browser"
)

func TestRepositoryVisibilityHTTPAuthorization(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-repository-visibility")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	const (
		owner          = "11111111-1111-4111-8111-111111111111"
		siblingMember  = "22222222-2222-4222-8222-222222222222"
		foreignMember  = "33333333-3333-4333-8333-333333333333"
		enterpriseOnly = "44444444-4444-4444-8444-444444444444"
		activeGuest    = "55555555-5555-4555-8555-555555555555"
		ent            = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		foreignEnt     = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		repositoryID   = "abcdefffabcdefffabcdefffabcdefff"
	)
	seedRepositoryTestAccounts(t, db, owner, siblingMember, foreignMember, enterpriseOnly, activeGuest)
	active := identitycomposition.ActiveAccountLookup(db)
	memberships := newMembershipStore(db, root.ID, active)
	organizations := orgcomposition.New(db, root.ID, orgcomposition.Dependencies{
		ActiveAccount: active, OpenOrganization: membershipdb.OpenOrganization,
		FormalRoster: membershipdb.OrganizationRoster, OrganizationMember: memberships.OrganizationMember,
		ParentIDs: membershipdb.ParentIDs, EnterpriseScope: enterprisecomposition.ResourceScope,
	})
	for _, id := range []string{ent, foreignEnt} {
		if _, err := root.Collection("enterprises").Doc(id).Create(ctx, map[string]string{"name": "Enterprise"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return membershipdb.OpenEnterprise(tx, root, ent, enterpriseOnly)
	}); err != nil {
		t.Fatal(err)
	}
	for _, eid := range []string{ent, foreignEnt} {
		if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			return membershipdb.WriteEnterpriseRole(tx, root, eid, owner, "owner")
		}); err != nil {
			t.Fatal(err)
		}
	}
	newOrganization := func(actor, enterpriseID string) string {
		t.Helper()
		id, err := organizations.Create(ctx, actor, "Organization")
		if err != nil {
			t.Fatal(err)
		}
		if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			_, err := organizations.EnterpriseAffiliation(tx, root, actor, id, enterpriseID, &enterprisecontract.AffiliationChange{Attached: true})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	org := newOrganization(owner, ent)
	newOrganization(siblingMember, ent)
	newOrganization(foreignMember, foreignEnt)
	repos := newRepositoryRuntime(db, root.ID, repositoryDependencies(db, root.ID, organizations))
	if err := repos.CreateRepository(ctx, owner, repositoryID, "Visibility test", "ORGANIZATION", org, "old-slug"); err != nil {
		t.Fatal(err)
	}
	issueOps := newIssues(nil, nil, repos)
	createdIssue, err := issueOps.Create(ctx, owner, repositoryID, "visibility-issue", issue.Content{Title: "Test issue"})
	if err != nil || createdIssue.Number != 1 {
		t.Fatalf("create issue: %+v, %v", createdIssue, err)
	}
	mux := http.NewServeMux()
	authenticator := identitycomposition.NewAuthenticator(root.ID, "", nil)
	authenticator.BindAccounts(nil, identitycomposition.NewSessions(db, "https://access.line.me", "1000000001", root.ID))
	repocomposition.Register(mux, repos.Repositories, authenticator)
	objectcomposition.Register(mux, newObjects(repos), authenticator)
	enterpriseEntry := enterprisecomposition.New(db, root.ID, enterprisecomposition.Membership{Role: memberships.EnterpriseRole})
	governanceErrors := append(orgcomposition.ErrorResponses(), enterprisecomposition.ErrorResponses()...)
	teams := teamcomposition.New(db, root.ID, teamcomposition.Dependencies{TeamMember: memberships.TeamMember})
	links := enterprisecomposition.ResourceLinks{Affiliation: organizations.EnterpriseAffiliation, Organizations: organizations.EnterpriseOrganizations, Teams: teams.EnterpriseTeams}
	enterprisecomposition.Register(mux, authenticator, governanceErrors, enterpriseEntry, links)
	labels, milestones := newRepositoryContentStores(repos)
	issuecomposition.Register(mux, issueOps, authenticator)
	discussioncomposition.Register(mux, newDiscussions(labels, repos), authenticator)
	milestonecomposition.Register(mux, milestones, authenticator)
	registerWiki(mux, authenticator, repos)
	registerChanges(mux, authenticator, repos)
	labelcomposition.Register(mux, labels, authenticator)
	detail := "/api/v1/repositories/" + repositoryID
	rename := httptest.NewRequest(http.MethodPatch, detail+"/name", strings.NewReader(`{"name":"Visibility test","slug":"new-slug","expectedVersion":1}`))
	rename.Header.Set("Content-Type", "application/json")
	renamed := httptest.NewRecorder()
	mux.ServeHTTP(renamed, rename.WithContext(authentication.WithPrincipal(ctx, authentication.Principal{ID: owner})))
	if renamed.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", renamed.Code, renamed.Body)
	}
	labelsPath := detail + "/labels"
	write := func(actor, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "visibility-test-label")
		if actor != "" {
			req = req.WithContext(authentication.WithPrincipal(ctx, authentication.Principal{ID: actor}))
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		return response
	}
	enterpriseAudienceRevision := 1
	change := func(actor, target string, revision, expected int) {
		t.Helper()
		res := write(actor, http.MethodPatch, detail+"/visibility", fmt.Sprintf(`{"visibility":%q,"expectedVersion":%d,"expectedEnterpriseAudienceRevision":%d}`, target, revision, enterpriseAudienceRevision))
		if res.Code != expected {
			t.Fatalf("visibility %s returned %d, want %d: %s", target, res.Code, expected, res.Body)
		}
	}
	if res := write(owner, http.MethodPost, labelsPath, `{"name":"Public label"}`); res.Code != 200 && res.Code != 201 {
		t.Fatalf("seed label: %d %s", res.Code, res.Body)
	}
	overview := detail + "/overview"
	alias := "/api/v1/owners/organization/" + org + "/repositories/old-slug/issues/1"
	repo := root.Collection("repositories").Doc(repositoryID)
	check := func(actor, path string, code int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if actor != "" {
			req = req.WithContext(authentication.WithPrincipal(ctx, authentication.Principal{ID: actor}))
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != code || res.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("GET %s as %q: got %d %s %s, want %d no-store", path, actor, res.Code, res.Header().Get("Cache-Control"), res.Body, code)
		}
		return res
	}
	setVisibility := func(value any) {
		t.Helper()
		if _, err := repo.Update(ctx, []firestore.Update{{Path: "visibility", Value: value}}); err != nil {
			t.Fatal(err)
		}
	}
	if snapshot, err := repo.Get(ctx); err != nil || snapshot.Data()["visibility"] != "private" {
		t.Fatalf("new repository must persist private visibility: %v, %v", snapshot, err)
	}
	check(owner, overview, http.StatusOK)
	check("", overview, http.StatusNotFound)

	check("", labelsPath, http.StatusNotFound)
	change(owner, "internal", 2, http.StatusOK)
	change(owner, "internal", 2, http.StatusOK)
	change(owner, "private", 2, http.StatusConflict)
	check(siblingMember, overview, http.StatusOK)
	check(siblingMember, alias, http.StatusOK)
	check(siblingMember, labelsPath, http.StatusOK)
	check(siblingMember, detail, http.StatusNotFound)
	check(foreignMember, overview, http.StatusNotFound)
	check(enterpriseOnly, overview, http.StatusNotFound)
	check(activeGuest, overview, http.StatusNotFound)
	check("", overview, http.StatusNotFound)
	if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, repositoryID, activeGuest, auth.RoleRead); err != nil {
		t.Fatal(err)
	}
	check(activeGuest, overview, http.StatusOK)
	linkPath := func(enterprise string) string {
		return "/api/v1/enterprises/" + enterprise + "/organizations/" + org + "/affiliation"
	}
	setLink := func(actor, enterprise string, attached bool, revision int, expected int) {
		t.Helper()
		res := write(actor, http.MethodPut, linkPath(enterprise), fmt.Sprintf(`{"attached":%t,"expectedRevision":%d}`, attached, revision))
		if res.Code != expected {
			t.Fatalf("affiliation got %d want %d: %s", res.Code, expected, res.Body)
		}
	}
	setLink(siblingMember, ent, false, 1, http.StatusNotFound)
	setLink(owner, ent, false, 1, http.StatusOK)
	setLink(owner, ent, false, 1, http.StatusOK)
	check(siblingMember, overview, http.StatusNotFound)
	check(activeGuest, overview, http.StatusOK)

	enterpriseAudienceRevision = 0
	change(activeGuest, "public", 3, http.StatusNotFound)
	change(owner, "internal", 3, http.StatusBadRequest)
	for i, enterprise := range []string{ent, foreignEnt} {
		setLink(owner, enterprise, true, 2+i*2, http.StatusOK)
		enterpriseAudienceRevision = 1
		change(owner, "internal", 3, http.StatusConflict)
		revision := int64(i*2 + 3)
		history, err := root.Collection("organizations").Doc(org).Collection("enterpriseLinkChanges").Doc(fmt.Sprint(revision)).Get(ctx)
		if err != nil || history.Data()["enterpriseId"] != enterprise || history.Data()["actorUserId"] != owner || history.Data()["revision"] != revision {
			t.Fatalf("unexpected enterprise attachment receipt for revision %d: %v %v", revision, history, err)
		}
		check(siblingMember, overview, http.StatusNotFound)
		check(foreignMember, overview, http.StatusNotFound)
		check(activeGuest, overview, http.StatusOK)
		change(owner, "internal", 2, http.StatusConflict)
		setLink(owner, enterprise, false, int(revision), http.StatusOK)
	}
	enterpriseAudienceRevision = 0
	change(owner, "public", 3, http.StatusOK)
	for _, section := range []string{"issues", "discussions", "milestones", "wiki-pages"} {
		res := check("", detail+"/"+section, http.StatusOK)
		if strings.Contains(res.Body.String(), owner) {
			t.Fatalf("private account ID in public %s response: %s", section, res.Body)
		}
		if res := write("", http.MethodPost, detail+"/"+section, `{}`); res.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous %s write returned %d", section, res.Code)
		}
	}
	check("", detail+"/objects", http.StatusUnauthorized)
	check(foreignMember, detail+"/objects", http.StatusNotFound)
	for _, header := range []struct{ name, value string }{{"Cookie", "__Host-session=invalid"}, {"Authorization", "invalid"}} {
		req := httptest.NewRequest(http.MethodGet, detail+"/issues", nil)
		req.Header.Set(header.name, header.value)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != http.StatusUnauthorized || strings.Contains(res.Body.String(), "Test issue") {
			t.Fatalf("invalid %s credential: %d %s", header.name, res.Code, res.Body)
		}
	}
	issuePath := detail + "/issues/" + createdIssue.ID
	for _, body := range []string{`{"title":"Test issue","body":"","state":"completed","closeReason":"not_planned","expectedVersion":1}`, `{"title":"Test issue","body":"","state":"open","expectedVersion":2}`} {
		if res := write(owner, "PATCH", issuePath, body); res.Code != 200 {
			t.Fatal(res.Code, res.Body)
		}
	}
	historyPath := issuePath + "/changes?from=2&to=3"
	reopen := check("", historyPath, 200)
	for _, fragment := range []string{`"before":"not_planned"`, `"after":"open"`, `"field":"closeReason"`} {
		if !strings.Contains(reopen.Body.String(), fragment) {
			t.Fatal(reopen.Body)
		}
	}
	check("", issuePath+"/changes?from=3&to=2", 400)
	check("", issuePath+"/changes?from=2&to=3&toResource=foreign", 400)
	check("", issuePath+"/changes?from=1&to=4", 404)
	if unchanged := check("", issuePath+"/changes?from=1&to=3", 200); !strings.Contains(unchanged.Body.String(), `"fields":[]`) {
		t.Fatal(unchanged.Body)
	}
	children := []string{historyPath}
	var wikiID string
	for _, fixture := range []struct{ section, body string }{
		{"discussions", `{"title":"Test discussion","body":"Opening post"}`},
		{"milestones", `{"title":"Test milestone","body":"Acceptance","dueDate":""}`},
		{"wiki-pages", `{"title":"Test wiki","body":"Field notes"}`},
	} {
		path := detail + "/" + fixture.section
		created := write(owner, http.MethodPost, path, fixture.body)
		var resource struct{ ID string }
		if created.Code < 200 || created.Code >= 300 || json.Unmarshal(created.Body.Bytes(), &resource) != nil || resource.ID == "" {
			t.Fatalf("create %s: %d %s", path, created.Code, created.Body)
		}
		path += "/" + resource.ID
		children = append(children, path)
		switch fixture.section {
		case "wiki-pages":
			wikiID = resource.ID
			if edit := write(owner, "PATCH", path, `{"title":"Test wiki","body":"Revised notes","expectedVersion":1}`); edit.Code != 200 {
				t.Fatal(edit.Code, edit.Body)
			}
			comparison := path + "/changes?from=1&to=2"
			wikiDiff := check("", comparison, 200)
			if !strings.Contains(wikiDiff.Body.String(), `"before":"Field notes"`) || !strings.Contains(wikiDiff.Body.String(), `"after":"Revised notes"`) {
				t.Fatal(wikiDiff.Body)
			}
			children = append(children, path+"/revisions", comparison)
		case "discussions":
			path += "/comments"
			comment := write(owner, http.MethodPost, path, `{"body":"Test reply"}`)
			if comment.Code < 200 || comment.Code >= 300 {
				t.Fatalf("create comment: %d %s", comment.Code, comment.Body)
			}
			children = append(children, path)
		}
	}
	for _, path := range children {
		response := check("", path, http.StatusOK)
		for _, field := range []string{owner, `"authorId"`, `"creatorId"`, `"author":`} {
			if strings.Contains(response.Body.String(), field) {
				t.Fatalf("unexpected attribution in %s: %s", path, response.Body)
			}
		}
	}
	// When the source has removed a revision, historical text must not be reconstructed.
	if _, err := repo.Collection("wikiPages").Doc(wikiID).Collection("revisions").Doc("0000000000000001").Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if hidden := check("", detail+"/wiki-pages/"+wikiID+"/changes?from=1&to=2", 404); strings.Contains(hidden.Body.String(), "Field notes") {
		t.Fatal(hidden.Body)
	}
	labelResult := check("", labelsPath, http.StatusOK)
	if !strings.Contains(labelResult.Body.String(), "Public label") || strings.Contains(labelResult.Body.String(), owner) {
		t.Fatalf("unexpected label projection: %s", labelResult.Body)
	}
	if response := write("", http.MethodPost, labelsPath, `{"name":"Unexpected"}`); response.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous label write: %d %s", response.Code, response.Body)
	}
	var projection map[string]any
	res := check("", overview, http.StatusOK)
	if err := json.Unmarshal(res.Body.Bytes(), &projection); err != nil || len(projection) != 3 || projection["id"] != repositoryID || projection["slug"] != "new-slug" {
		t.Fatalf("unexpected overview %s (%v)", res.Body, err)
	}
	if res := check("", alias, http.StatusOK); !strings.Contains(res.Body.String(), "/new-slug/issues/1") {
		t.Fatalf("unexpected canonical location: %s", res.Body)
	}
	check(foreignMember, detail, http.StatusNotFound)
	check("", detail, http.StatusUnauthorized)

	for _, tc := range []struct {
		actor  string
		action auth.RepositoryPermission
		want   bool
	}{
		{"", auth.ViewRepositoryOverview, true},
		{"", auth.ViewRepositoryCollaboration, true},
		{"", auth.OpenIssue, false},
		{"", auth.ViewRepository, false},
		{foreignMember, auth.ViewRepositoryOverview, true},
		{foreignMember, auth.ViewRepositoryCollaboration, true},
		{foreignMember, auth.OpenIssue, false},
		{foreignMember, auth.ParticipateInDiscussions, false},
		{foreignMember, auth.WriteRepositoryContent, false},
	} {
		err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			got, err := repos.AllowsRepository(tx, repositoryID, org, tc.actor, tc.action)
			if got != tc.want {
				t.Errorf("permission %v as %q = %v, want %v", tc.action, tc.actor, got, tc.want)
			}
			return err
		}, firestore.ReadOnly)
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Collection("users").Doc(foreignMember).Update(ctx, []firestore.Update{{Path: "state", Value: "disabled"}}); err != nil {
		t.Fatal(err)
	}
	check(foreignMember, overview, http.StatusNotFound)
	if out := os.Getenv("MINIAPP_BROWSER_EXPORT"); out != "" {
		t.Run("anonymous browser reads overview", func(t *testing.T) {
			t.Setenv("FRONTEND_DIR", out)
			if err := browser.Register(mux); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewTLSServer(mux)
			defer server.Close()
			cmd := exec.CommandContext(t.Context(), "python3", "testdata/repository_visibility_browser.py", server.URL, repositoryID, org)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, output)
			}
		})
	}
	change(owner, "private", 4, http.StatusOK)
	check("", labelsPath, http.StatusNotFound)
	for _, section := range []string{"issues", "discussions", "milestones", "wiki-pages"} {
		check("", detail+"/"+section, http.StatusNotFound)
	}
	for _, path := range children {
		check("", path, http.StatusNotFound)
	}
	receipt, err := repo.Collection("changes").Doc("5").Get(ctx)
	if err != nil || receipt.Data()["previousVisibility"] != "public" || receipt.Data()["visibility"] != "private" {
		t.Fatalf("visibility receipt: %v %v", receipt, err)
	}
	check("", overview, http.StatusNotFound)
	check("", alias, http.StatusNotFound)
	check(activeGuest, overview, http.StatusOK)
	if out := os.Getenv("MINIAPP_BROWSER_EXPORT"); out != "" {
		t.Run("owner confirms visibility in Chromium", func(t *testing.T) {
			t.Setenv("FRONTEND_DIR", out)
			admin := http.NewServeMux()
			enterprisecomposition.Register(admin, repositoryTestActor(owner), governanceErrors, enterpriseEntry, links)
			repocomposition.Register(admin, repos.Repositories, repositoryTestActor(owner))
			explorecomposition.Register(admin, searchcomposition.Repositories(repos.Repositories), repositoryTestActor(owner))
			admin.HandleFunc("GET /api/v1/miniapp/config", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"liffId":"fixture"}`))
			})
			admin.HandleFunc("POST /api/v1/session", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"user":{"userId":%q,"displayName":"Fixture"},"csrfToken":%q,"expiresAt":%q}`,
					owner, strings.Repeat("c", 43), time.Now().UTC().Add(time.Hour).Format(time.RFC3339))
			})
			if err := browser.Register(admin); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewTLSServer(admin)
			defer server.Close()
			browserOrganization, err := organizations.Create(ctx, owner, "Browser organization")
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), "python3", "testdata/repository_visibility_settings_browser.py", server.URL, repositoryID, ent, browserOrganization, org+"/new-slug")
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, output)
			}
			check("", overview, http.StatusNotFound)
		})
	}
	// Two deliveries of the same attachment must establish one generation.
	attachment := make(chan int, 2)
	for range 2 {
		go func() {
			attachment <- write(owner, http.MethodPut, linkPath(ent), `{"attached":true,"expectedRevision":6}`).Code
		}()
	}
	for range 2 {
		if code := <-attachment; code != http.StatusOK {
			t.Fatalf("concurrent attachment got %d", code)
		}
	}
	settings := check(owner, detail+"/visibility", http.StatusOK)
	var current struct {
		Version                    int `json:"version"`
		EnterpriseAudienceRevision int `json:"enterpriseAudienceRevision"`
	}
	if err := json.Unmarshal(settings.Body.Bytes(), &current); err != nil || current.EnterpriseAudienceRevision != 7 {
		t.Fatalf("concurrent attach returned unexpected settings %s (%v)", settings.Body, err)
	}
	change(owner, "internal", current.Version, http.StatusConflict)
	enterpriseAudienceRevision = current.EnterpriseAudienceRevision
	change(owner, "internal", current.Version, http.StatusOK)
	check(siblingMember, overview, http.StatusOK)
	check(activeGuest, overview, http.StatusOK)
	t.Run("archive preserves authorized history and closes writes", func(t *testing.T) {
		state := check(owner, detail, http.StatusOK)
		var current struct {
			Version int64 `json:"version"`
		}
		if err := json.Unmarshal(state.Body.Bytes(), &current); err != nil {
			t.Fatal(err)
		}
		archive := func(actor string, archived bool, version int64, fullName, reason string, want int) {
			t.Helper()
			res := write(actor, http.MethodPut, detail+"/archive", fmt.Sprintf(`{"archived":%t,"expectedVersion":%d,"fullName":%q,"reason":%q}`, archived, version, fullName, reason))
			if res.Code != want {
				t.Fatalf("archive %t got %d want %d: %s", archived, res.Code, want, res.Body)
			}
		}
		name := org + "/new-slug"
		archive(activeGuest, true, current.Version, name, "專案結束", http.StatusNotFound)
		archive(owner, true, current.Version, "wrong", "專案結束", http.StatusBadRequest)
		archive(owner, true, current.Version, name, "專案結束", http.StatusOK)
		archive(owner, true, current.Version, name, "專案結束", http.StatusOK)
		check(siblingMember, overview, http.StatusOK)
		check(siblingMember, alias, http.StatusOK)
		check(activeGuest, detail, http.StatusOK)
		if res := write(owner, http.MethodPost, labelsPath, `{"name":"封存時新增"}`); res.Code != http.StatusNotFound {
			t.Fatalf("archived label write: %d %s", res.Code, res.Body)
		}
		if _, err := issueOps.Create(ctx, owner, repositoryID, "blocked-archive-issue", issue.Content{Title: "新議題"}); err == nil {
			t.Fatal("archived repository accepted a new issue")
		}
		check(siblingMember, labelsPath, http.StatusOK)
		archive(owner, false, current.Version, name, "", http.StatusConflict)
		archive(owner, false, current.Version+1, name, "", http.StatusOK)
		if _, err := issueOps.Create(ctx, owner, repositoryID, "reopened-archive-issue", issue.Content{Title: "新議題"}); err != nil {
			t.Fatal(err)
		}
	})
	for _, invalid := range []any{"unknown", firestore.Delete} {
		setVisibility(invalid)
		check(owner, overview, http.StatusServiceUnavailable)
	}
}
