package bootstrap

import (
	"encoding/json"
	"fmt"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	authorization "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	issue "github.com/963sup/line-mini-app-bot/internal/business/issue"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	object "github.com/963sup/line-mini-app-bot/internal/business/object"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	projectcomposition "github.com/963sup/line-mini-app-bot/internal/business/project/composition"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"google.golang.org/api/iterator"
)

type projectDeliveryActor struct {
	actor          string
	calls          int
	beforeDelivery func()
}

func (a *projectDeliveryActor) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	a.calls++
	if a.calls == 2 {
		a.beforeDelivery()
	}
	return a.actor, "", true
}

func TestProjectSourceAuthorizationMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-project-source-auth")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const creator = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const reader = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	const foreignActor = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	seedRepositoryTestAccounts(t, db, owner, creator, reader, foreignActor)
	members := newMembershipStore(db, root.ID)
	organizations := orgcomposition.New(db, root.ID, orgcomposition.Dependencies{OpenOrganization: membershipdb.OpenOrganization, ParentIDs: membershipdb.ParentIDs, OrganizationMember: members.OrganizationMember})
	org, err := organizations.Create(ctx, owner, "Project owner")
	if err != nil {
		t.Fatal(err)
	}
	foreignOrg, err := organizations.Create(ctx, foreignActor, "Other tenant")
	if err != nil {
		t.Fatal(err)
	}
	memberRef := func(actor string) *firestore.DocumentRef {
		return root.Collection("memberships").Doc(firestorekey.Encode("organization", org, actor))
	}
	setMember := func(t *testing.T, actor, state string) {
		t.Helper()
		if _, err := memberRef(actor).Set(ctx, map[string]any{"resourceType": "organization", "resourceId": org, "userId": actor, "status": state, "role": "member", "generation": 1, "version": firestore.Increment(1)}, firestore.MergeAll); err != nil {
			t.Fatal(err)
		}
	}
	setMember(t, creator, "active")
	setMember(t, reader, "active")
	repos := newRepositoryRuntime(db, root.ID, repositoryDependencies(db, root.ID, organizations))
	rid, foreignRID := strings.Repeat("1", 32), strings.Repeat("2", 32)
	if err := repos.CreateRepository(ctx, owner, rid, "Inputs", "ORGANIZATION", org, "fixture-"+rid); err != nil {
		t.Fatal(err)
	}
	if err := repos.CreateRepository(ctx, foreignActor, foreignRID, "Foreign inputs", "ORGANIZATION", foreignOrg, "fixture-"+foreignRID); err != nil {
		t.Fatal(err)
	}
	setRole := func(t *testing.T, actor string, role authorization.RepositoryRole) {
		t.Helper()
		if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, rid, actor, role); err != nil {
			t.Fatal(err)
		}
	}
	setRole(t, creator, "write")
	setRole(t, reader, "read")
	labels, milestones := newRepositoryContentStores(repos)
	issues := newIssues(labels, milestones, repos)
	localIssue, err := issues.Create(ctx, owner, rid, "project-issue-fixture", issue.Content{Title: "Assigned issue"})
	if err != nil {
		t.Fatal(err)
	}
	foreignIssue, err := issues.Create(ctx, foreignActor, foreignRID, "project-issue-fixture", issue.Content{Title: "Private foreign issue"})
	if err != nil {
		t.Fatal(err)
	}
	work, err := newObjects(repos).Create(ctx, owner, rid, "project-object-fixture", object.Content{Name: "Inspection work", Type: object.TypeWork, Quantity: "5", Unit: "SET"})
	if err != nil {
		t.Fatal(err)
	}
	projects := newProjects(db, root.ID, repos, organizations)
	base := "/api/v1/owners/organization/" + org + "/projects"
	foreignBase := "/api/v1/owners/organization/" + foreignOrg + "/projects"
	call := func(t *testing.T, actor, method, path, body, key string, want int, output any) string {
		t.Helper()
		mux := http.NewServeMux()
		projectcomposition.Register(mux, projects, repositoryTestActor(actor))
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want || output != nil && json.Unmarshal(w.Body.Bytes(), output) != nil {
			t.Fatalf("%s %s for %s got %d want %d: %s", method, path, actor, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	t.Run("disabled personal owner cannot create or leave receipts", func(t *testing.T) {
		const inactive = "10101010-1010-4010-8010-101010101010"
		if _, err := db.Collection("users").Doc(inactive).Set(ctx, map[string]any{"state": "disabled"}); err != nil {
			t.Fatal(err)
		}
		call(t, inactive, http.MethodPost, "/api/v1/owners/user/"+inactive+"/projects", `{"title":"Denied","body":""}`, "disabled-create-key", http.StatusForbidden, nil)
		parent := root.Collection("users").Doc(inactive)
		rows, err := parent.Collection("projects").Documents(ctx).GetAll()
		if err != nil || len(rows) != 0 {
			t.Fatalf("denied project rows: %v %v", rows, err)
		}
		for _, group := range []string{"projects", "projectCreationScopes"} {
			it := parent.Collection(group).DocumentRefs(ctx)
			if _, err := it.Next(); err != iterator.Done {
				t.Fatalf("denied creation touched %s: %v", group, err)
			}
		}
	})
	t.Run("anonymous reads only public collaboration references", func(t *testing.T) {
		var p publicapi.Project
		call(t, owner, http.MethodPost, base, fmt.Sprintf(`{"title":"Public board","body":"","defaultRepositoryId":%q}`, rid), "public-projection-fixture", http.StatusOK, &p)
		path := base + "/" + p.Id
		for i, ref := range []struct{ kind, id string }{{"issue", localIssue.ID}, {"object", work.ID}} {
			call(t, owner, http.MethodPost, path+"/items", fmt.Sprintf(`{"sourceType":%q,"sourceId":%q,"expectedVersion":%d}`, ref.kind, ref.id, i+1), "", http.StatusOK, nil)
		}
		call(t, owner, http.MethodPut, path+"/access", `{"visibility":"public","baseRole":"none","expectedVersion":3}`, "", http.StatusNoContent, nil)
		setVisibility := func(value string) {
			t.Helper()
			if _, err := root.Collection("repositories").Doc(rid).Update(ctx, []firestore.Update{{Path: "visibility", Value: value}}); err != nil {
				t.Fatal(err)
			}
		}
		setVisibility("public")
		t.Cleanup(func() { setVisibility("private") })
		var page publicapi.ProjectItemPage
		body := call(t, "", http.MethodGet, path+"/items", "", "", http.StatusOK, &page)
		if len(page.Items) != 1 || page.Items[0].SourceId != localIssue.ID || strings.Contains(body, work.ID) {
			t.Fatalf("public projection: %s", body)
		}
		setVisibility("private")
		body = call(t, "", http.MethodGet, path+"/items", "", "", http.StatusOK, &page)
		if len(page.Items) != 0 || page.NextCursor != "" || strings.Contains(body, rid) {
			t.Fatalf("private source remained: %s", body)
		}
		call(t, owner, http.MethodPut, path+"/access", `{"visibility":"private","baseRole":"none","expectedVersion":4}`, "", http.StatusNoContent, nil)
	})
	t.Run("source revoked after snapshot before delivery", func(t *testing.T) {
		for _, method := range []string{http.MethodGet, http.MethodPatch} {
			t.Run(method, func(t *testing.T) {
				var p publicapi.Project
				call(t, creator, http.MethodPost, base, fmt.Sprintf(`{"title":"Sensitive project","body":"","defaultRepositoryId":%q}`, rid), "snapshot-project-"+method, http.StatusOK, &p)
				guard := &projectDeliveryActor{actor: creator, beforeDelivery: func() { setRole(t, creator, "") }}
				t.Cleanup(func() { setRole(t, creator, "write") })
				mux := http.NewServeMux()
				projectcomposition.Register(mux, projects, guard)
				path := base + "/" + p.Id
				body := ""
				if method == http.MethodPatch {
					body = `{"title":"Committed rename","body":"","expectedVersion":1}`
				}
				r := httptest.NewRequest(method, path, strings.NewReader(body))
				if body != "" {
					r.Header.Set("Content-Type", "application/json")
				}
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, r)
				if guard.calls != 2 || w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), rid) || strings.Contains(w.Body.String(), p.Id) {
					t.Fatalf("delivery calls=%d status=%d body=%s", guard.calls, w.Code, w.Body)
				}
				var current publicapi.Project
				call(t, creator, http.MethodGet, path, "", "", http.StatusOK, &current)
				if current.DefaultRepositoryId != nil || method == http.MethodPatch && (current.Version != 2 || current.Title != "Committed rename") {
					t.Fatalf("post-delivery state: %+v", current)
				}
			})
		}
	})
	t.Run("statistics distinguish initial and currently linked visible projects", func(t *testing.T) {
		source := strings.Repeat("3", 32)
		if err := repos.CreateRepository(ctx, owner, source, "Metrics source", "ORGANIZATION", org, "metrics-source"); err != nil {
			t.Fatal(err)
		}
		var primary, personal publicapi.Project
		call(t, owner, http.MethodPost, base, fmt.Sprintf(`{"title":"Primary","body":"","defaultRepositoryId":%q}`, source), "metrics-first-project", http.StatusOK, &primary)
		privateBase := "/api/v1/owners/user/" + owner + "/projects"
		call(t, owner, http.MethodPost, privateBase, `{"title":"Personal","body":""}`, "metrics-personal-project", http.StatusOK, &personal)
		personalPath := privateBase + "/" + personal.Id
		call(t, owner, http.MethodPatch, personalPath, fmt.Sprintf(`{"title":"Personal","body":"","expectedVersion":1,"linkRepositoryId":%q}`, source), "", http.StatusOK, nil)
		assertCounts := func(actor string, initial, linked int64) {
			t.Helper()
			mux := http.NewServeMux()
			repocomposition.Register(mux, repos.Repositories, repositoryTestActor(actor))
			request := httptest.NewRequest(http.MethodGet, "/api/v1/repositories/"+source+"/statistics", nil)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, request)
			var stats publicapi.RepositoryStatistics
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &stats) != nil || stats.Projects != initial || stats.LinkedProjects != linked {
				t.Fatalf("statistics for %s: %d %s, expected initial=%d linked=%d", actor, w.Code, w.Body, initial, linked)
			}
		}
		assertCounts(owner, 1, 2)
		call(t, owner, http.MethodPatch, base+"/"+primary.Id, fmt.Sprintf(`{"title":"Primary","body":"","expectedVersion":1,"unlinkRepositoryId":%q}`, source), "", http.StatusOK, nil)
		assertCounts(owner, 1, 1)
		if err := repocomposition.SeedTestCollaboration(t, ctx, db, root.ID, source, reader, "read"); err != nil {
			t.Fatal(err)
		}
		assertCounts(reader, 0, 0)
		call(t, owner, http.MethodPut, personalPath+"/grants/user/"+reader, `{"role":"read","expectedVersion":2}`, "", http.StatusNoContent, nil)
		assertCounts(reader, 0, 1)
		call(t, owner, http.MethodDelete, personalPath+"/grants/user/"+reader+"?expectedVersion=3", "", "", http.StatusNoContent, nil)
		assertCounts(reader, 0, 0)
	})
	t.Run("enterprise publishing policy and inherited team grant", func(t *testing.T) {
		set := func(ref *firestore.DocumentRef, values map[string]any) {
			t.Helper()
			if _, err := ref.Set(ctx, values, firestore.MergeAll); err != nil {
				t.Fatal(err)
			}
		}
		var p publicapi.Project
		call(t, owner, http.MethodPost, base, `{"title":"Governed project","body":""}`, "project-policy-fixture", http.StatusOK, &p)
		path := base + "/" + p.Id
		const enterprise = "12345678-1111-4111-8111-123456789abc"
		ent := root.Collection("enterprises").Doc(enterprise)
		orgRef := root.Collection("organizations").Doc(org)
		set(ent, map[string]any{"name": "Governance", "privateProjectsOnly": true})
		set(orgRef, map[string]any{"enterpriseId": enterprise, "enterpriseLinkRevision": int64(1)})
		t.Cleanup(func() { set(orgRef, map[string]any{"enterpriseId": "", "enterpriseLinkRevision": int64(2)}) })
		call(t, owner, http.MethodPut, path+"/access", `{"visibility":"public","baseRole":"none","expectedVersion":1}`, "", http.StatusForbidden, nil)
		call(t, "", http.MethodGet, path, "", "", http.StatusNotFound, nil)
		set(ent, map[string]any{"privateProjectsOnly": false})
		call(t, owner, http.MethodPut, path+"/access", `{"visibility":"public","baseRole":"none","expectedVersion":1}`, "", http.StatusNoContent, nil)
		call(t, "", http.MethodGet, path, "", "", http.StatusOK, nil)
		call(t, owner, http.MethodPut, path+"/access", `{"visibility":"private","baseRole":"none","expectedVersion":2}`, "", http.StatusNoContent, nil)

		const ancestor = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
		const child = "ffffffff-ffff-4fff-8fff-ffffffffffff"
		for _, id := range []string{ancestor, child} {
			set(root.Collection("teams").Doc(id), map[string]any{"managementScope": "organization", "managementId": org, "status": "ACTIVE"})
		}
		team := root.Collection("teams").Doc(child)
		set(team, map[string]any{"parentTeamId": ancestor})
		set(root.Collection("memberships").Doc(firestorekey.Encode("team", child, reader)), map[string]any{"resourceType": "team", "resourceId": child, "userId": reader, "status": "active", "role": "member", "generation": int64(1), "version": int64(1), "parentKind": "organization", "parentId": org, "parentGeneration": int64(1)})
		call(t, owner, http.MethodPut, path+"/grants/team/"+ancestor, `{"role":"write","expectedVersion":3}`, "", http.StatusNoContent, nil)
		var asTeam publicapi.Project
		call(t, reader, http.MethodGet, path, "", "", http.StatusOK, &asTeam)
		if !asTeam.CanEdit || asTeam.CanManage {
			t.Fatalf("team rights: %+v", asTeam)
		}
		set(team, map[string]any{"parentTeamId": ""})
		call(t, reader, http.MethodGet, path, "", "", http.StatusNotFound, nil)
		call(t, owner, http.MethodPut, path+"/grants/user/"+reader, `{"role":"read","expectedVersion":4}`, "", http.StatusNoContent, nil)
		call(t, owner, http.MethodDelete, path+"/grants/team/"+ancestor+"?expectedVersion=5", "", "", http.StatusNoContent, nil)
		var direct publicapi.Project
		call(t, reader, http.MethodGet, path, "", "", http.StatusOK, &direct)
		if direct.CanEdit || direct.CanManage {
			t.Fatalf("direct rights: %+v", direct)
		}
	})
	t.Run("project roles do not grant source access", func(t *testing.T) {
		var p publicapi.Project
		call(t, creator, http.MethodPost, base, fmt.Sprintf(`{"title":"Project governance","body":"","defaultRepositoryId":%q}`, rid), "governance-project-key", http.StatusOK, &p)
		path := base + "/" + p.Id
		itemState := path + "/item-state?itemId=" + strings.Repeat("e", 32) + "&desiredPresent=false"
		checkListed := func(actor string, want bool) {
			t.Helper()
			var page publicapi.ProjectPage
			call(t, actor, http.MethodGet, base, "", "", http.StatusOK, &page)
			found := false
			for _, project := range page.Items {
				found = found || project.Id == p.Id
			}
			if found != want {
				t.Fatalf("project listed for %s: %t, want %t", actor, found, want)
			}
		}
		checkListed(creator, true)
		checkListed(reader, false)
		call(t, foreignActor, http.MethodGet, base, "", "", http.StatusNotFound, nil)
		var state publicapi.ProjectItemState
		call(t, creator, http.MethodGet, itemState, "", "", http.StatusOK, &state)
		if !state.Matches || state.Present {
			t.Fatalf("unexpected item state: %+v", state)
		}
		call(t, foreignActor, http.MethodGet, itemState, "", "", http.StatusNotFound, nil)
		call(t, reader, http.MethodGet, path, "", "", http.StatusNotFound, nil)
		call(t, creator, http.MethodGet, path+"/grants", "", "", http.StatusForbidden, nil)
		var settings publicapi.ProjectAccessSettings
		call(t, owner, http.MethodGet, path+"/grants", "", "", http.StatusOK, &settings)
		if settings.Visibility != "private" || settings.BaseRole != "none" || len(settings.Grants) != 1 {
			t.Fatal(settings)
		}
		key := path + "/grants/user/" + foreignActor
		call(t, owner, http.MethodPut, key, `{"role":"admin","expectedVersion":1}`, "", http.StatusNoContent, nil)
		call(t, owner, http.MethodPut, key, `{"role":"admin","expectedVersion":1}`, "", http.StatusNoContent, nil)
		var admin publicapi.Project
		call(t, foreignActor, http.MethodGet, path, "", "", http.StatusOK, &admin)
		if !admin.CanManage || !admin.CanEdit || admin.DefaultRepositoryId != nil || (admin.LinkedRepositoryIds != nil && len(*admin.LinkedRepositoryIds) != 0) {
			t.Fatal(admin)
		}
		call(t, foreignActor, http.MethodPost, path+"/items", fmt.Sprintf(`{"sourceType":"issue","sourceId":%q,"expectedVersion":2}`, localIssue.ID), "", http.StatusNotFound, nil)
		call(t, owner, http.MethodPut, path+"/access", `{"visibility":"private","baseRole":"read","expectedVersion":2}`, "", http.StatusNoContent, nil)
		var member publicapi.Project
		call(t, reader, http.MethodGet, path, "", "", http.StatusOK, &member)
		if member.CanManage || member.CanEdit {
			t.Fatal(member)
		}
		checkListed(reader, true)
		call(t, reader, http.MethodGet, itemState, "", "", http.StatusForbidden, nil)
		setMember(t, creator, "removed")
		call(t, creator, http.MethodGet, path, "", "", http.StatusNotFound, nil)
		call(t, creator, http.MethodGet, base, "", "", http.StatusNotFound, nil)
		call(t, creator, http.MethodGet, itemState, "", "", http.StatusNotFound, nil)
		setMember(t, creator, "active")
		call(t, owner, http.MethodDelete, key+"?expectedVersion=3", "", "", http.StatusNoContent, nil)
		call(t, foreignActor, http.MethodGet, path, "", "", http.StatusNotFound, nil)
		call(t, owner, http.MethodPut, path+"/access", `{"visibility":"public","baseRole":"none","expectedVersion":4}`, "", http.StatusNoContent, nil)
		var public publicapi.Project
		call(t, "", http.MethodGet, path, "", "", http.StatusOK, &public)
		if public.CreatorId != "" || public.DefaultRepositoryId != nil || public.CanEdit || public.CanManage {
			t.Fatal(public)
		}
		call(t, owner, http.MethodPut, path+"/access", `{"visibility":"private","baseRole":"none","expectedVersion":5}`, "", http.StatusNoContent, nil)
		call(t, "", http.MethodGet, path, "", "", http.StatusNotFound, nil)
	})
	create := func(t *testing.T, key string) publicapi.Project {
		t.Helper()
		var project publicapi.Project
		call(t, creator, http.MethodPost, base, fmt.Sprintf(`{"title":"Test Project","body":"","defaultRepositoryId":%q}`, rid), key, http.StatusOK, &project)
		if project.Id == "" || project.OwnerId == nil || *project.OwnerId != org || project.Version != 1 {
			t.Fatalf("unexpected Project: %+v", project)
		}
		if _, err := root.Collection("organizations").Doc(org).Collection("projects").Doc(project.Id).Update(ctx, []firestore.Update{{Path: "baseRole", Value: "read"}}); err != nil {
			t.Fatal(err)
		}
		return project
	}
	documents := func(t *testing.T, collection *firestore.CollectionRef) []*firestore.DocumentSnapshot {
		t.Helper()
		rows, err := collection.Documents(ctx).GetAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	snapshot := func(t *testing.T, pid string) map[string]time.Time {
		t.Helper()
		ref := root.Collection("organizations").Doc(org).Collection("projects").Doc(pid)
		out := make(map[string]time.Time)
		read := func(ref *firestore.DocumentRef) {
			t.Helper()
			row, err := ref.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			out[ref.Path] = row.UpdateTime
		}
		read(ref)
		repository := root.Collection("repositories").Doc(rid)
		read(repository.Collection("issues").Doc(localIssue.ID))
		read(repository.Collection("objects").Doc(work.ID))
		read(root.Collection("repositories").Doc(foreignRID).Collection("issues").Doc(foreignIssue.ID))
		for _, name := range []string{"items", "linkedRepositories"} {
			for _, row := range documents(t, ref.Collection(name)) {
				out[row.Ref.Path] = row.UpdateTime
				if name == "items" {
					for _, stored := range documents(t, row.Ref.Collection("inspectionSubmissions")) {
						out[stored.Ref.Path] = stored.UpdateTime
					}
				}
			}
		}
		return out
	}
	unchanged := func(t *testing.T, pid string, before map[string]time.Time) {
		t.Helper()
		if !maps.Equal(before, snapshot(t, pid)) {
			t.Fatal("unexpected change to Project, linked source or inspection evidence")
		}
	}
	t.Run("creation", func(t *testing.T) {
		organizationRef := root.Collection("organizations").Doc(org)
		versions := func(t *testing.T) map[string]time.Time {
			t.Helper()
			out := make(map[string]time.Time)
			for _, collection := range []*firestore.CollectionRef{
				organizationRef.Collection("projects"),
				organizationRef.Collection("projectCreationScopes").Doc("without-source").Collection("receipts"),
			} {
				for _, doc := range documents(t, collection) {
					out[doc.Ref.Path] = doc.UpdateTime
				}
			}
			return out
		}
		for _, copySettings := range []bool{false, true} {
			name, body := "blank", `{"title":"Blank project","body":""}`
			var source *firestore.DocumentRef
			if copySettings {
				name = "copy"
				personal := "/api/v1/owners/user/" + creator + "/projects"
				var original publicapi.Project
				call(t, creator, http.MethodPost, personal, body, "personal-template-project", http.StatusOK, &original)
				call(t, creator, http.MethodPatch, personal+"/"+original.Id, `{"title":"Blank project","body":"","expectedVersion":1,"settings":{"fields":[{"id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","name":"Priority","options":["High"]}],"views":[]}}`, "", http.StatusOK, nil)
				source = root.Collection("users").Doc(creator).Collection("projects").Doc(original.Id)
				body = fmt.Sprintf(`{"title":"Copy","body":"","copyFrom":{"ownerType":"user","ownerId":%q,"projectId":%q}}`, creator, original.Id)
			}
			t.Run(name, func(t *testing.T) {
				key := "project-creation-" + name
				before := versions(t)
				call(t, foreignActor, http.MethodPost, base, body, key, http.StatusNotFound, nil)
				call(t, creator, http.MethodPost, foreignBase, body, key, http.StatusNotFound, nil)
				if copySettings {
					call(t, reader, http.MethodPost, base, body, key, http.StatusNotFound, nil)
				}
				if !maps.Equal(before, versions(t)) {
					t.Fatal("denied creation changed project documents or receipts")
				}
				var beforeSource *firestore.DocumentSnapshot
				if source != nil {
					var err error
					beforeSource, err = source.Get(ctx)
					if err != nil {
						t.Fatal(err)
					}
				}
				var created, replay publicapi.Project
				call(t, creator, http.MethodPost, base, body, key, http.StatusOK, &created)
				stable := versions(t)
				call(t, creator, http.MethodPost, base, body, key, http.StatusOK, &replay)
				if created.Id == "" || replay.Id != created.Id || created.OwnerId == nil || *created.OwnerId != org || created.CreatorId != creator || created.DefaultRepositoryId != nil || len(stable) != len(before)+2 {
					t.Fatalf("project or receipt scope: %+v", created)
				}
				if source != nil {
					updated, err := source.Get(ctx)
					if err != nil || !updated.UpdateTime.Equal(beforeSource.UpdateTime) || created.Id == source.ID || created.Settings == nil || len(created.Settings.Fields) != 1 || created.Settings.Fields[0].Name != "Priority" {
						t.Fatalf("copied project linked to original or missing settings: %+v (%v)", created, err)
					}
				}
				setMember(t, creator, "removed")
				call(t, creator, http.MethodPost, base, body, key, http.StatusNotFound, nil)
				call(t, creator, http.MethodPost, base, body, key+"-new", http.StatusNotFound, nil)
				setMember(t, creator, "active")
				if !maps.Equal(stable, versions(t)) {
					t.Fatal("replay or loss of destination membership changed project data")
				}
			})
		}
	})

	t.Run("independent repository sources", func(t *testing.T) {
		secondary := strings.Repeat("6", 32)
		if err := repos.CreateRepository(ctx, owner, secondary, "Second project source", "ORGANIZATION", org, "fixture-"+secondary); err != nil {
			t.Fatal(err)
		}
		if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, secondary, creator, "read"); err != nil {
			t.Fatal(err)
		}
		secondIssue, err := issues.Create(ctx, owner, secondary, "project-issue-fixture", issue.Content{Title: "Second repository issue"})
		if err != nil || secondIssue.Number != localIssue.Number || secondIssue.ID == localIssue.ID {
			t.Fatalf("expected distinct issues with the same repository-local number: %+v / %+v: %v", localIssue, secondIssue, err)
		}
		project := create(t, "project-independent-sources")
		path := base + "/" + project.Id
		call(t, creator, http.MethodPatch, path,
			fmt.Sprintf(`{"title":"Test Project","body":"","expectedVersion":%d,"linkRepositoryId":%q,"settings":{"fields":[{"id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","name":"Priority","options":["High"]}],"views":[]}}`, project.Version, secondary),
			"", http.StatusOK, &project)
		for _, source := range []issue.Issue{localIssue, secondIssue} {
			call(t, creator, http.MethodPost, path+"/items",
				fmt.Sprintf(`{"sourceType":"issue","sourceId":%q,"sourceRepositoryId":%q,"expectedVersion":%d}`, source.ID, source.RepositoryID, project.Version),
				"", http.StatusOK, &project)
		}
		var page publicapi.ProjectItemPage
		call(t, creator, http.MethodGet, path+"/items", "", "", http.StatusOK, &page)
		bySource := map[string]publicapi.ProjectItem{}
		for _, ref := range page.Items {
			bySource[ref.SourceRepositoryId] = ref
		}
		a, b := bySource[rid], bySource[secondary]
		if len(page.Items) != 2 || a.Id == b.Id || a.SourceId != localIssue.ID || b.SourceId != secondIssue.ID ||
			a.SourceUnavailable || b.SourceUnavailable || a.SourceTitle != localIssue.Title || b.SourceTitle != secondIssue.Title {
			t.Fatalf("same-number source references were mixed: %+v", page.Items)
		}
		setRole(t, creator, "")
		t.Cleanup(func() { setRole(t, creator, "write") })
		body := call(t, creator, http.MethodGet, path+"/items", "", "", http.StatusOK, &page)
		if strings.Contains(body, localIssue.Title) || strings.Contains(body, a.Id) || len(page.Items) != 1 ||
			page.Items[0].Id != b.Id || page.Items[0].SourceUnavailable || page.Items[0].SourceTitle != secondIssue.Title {
			t.Fatalf("revoked reference disclosed or available source lost: %s", body)
		}
		var copy publicapi.Project
		call(t, creator, http.MethodPost, base,
			fmt.Sprintf(`{"title":"Copy","body":"","copyFrom":{"ownerType":"organization","ownerId":%q,"projectId":%q}}`, org, project.Id),
			"project-copy-independent-sources", http.StatusOK, &copy)
		call(t, creator, http.MethodGet, base+"/"+copy.Id+"/items", "", "", http.StatusOK, &page)
		if copy.Id == project.Id || copy.DefaultRepositoryId != nil || copy.LinkedRepositoryIds != nil && len(*copy.LinkedRepositoryIds) != 0 ||
			copy.Settings == nil || len(copy.Settings.Fields) != 1 || copy.Settings.Fields[0].Name != "Priority" || len(page.Items) != 0 {
			t.Fatalf("copy did not isolate settings from links and references: %+v %+v", copy, page)
		}
	})

	t.Run("updates", func(t *testing.T) {
		secondary := strings.Repeat("4", 32)
		if err := repos.CreateRepository(ctx, owner, secondary, "Secondary source", "ORGANIZATION", org, "fixture-"+secondary); err != nil {
			t.Fatal(err)
		}
		if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, secondary, creator, "read"); err != nil {
			t.Fatal(err)
		}
		for _, action := range []string{"body", "settings", "link", "unlink", "progress", "archive"} {
			t.Run(action, func(t *testing.T) {
				p := create(t, "project-update-"+action)
				path := base + "/" + p.Id
				body, fields := "", ""
				switch action {
				case "body":
					body = "New project description"
				case "settings":
					fields = `,"settings":{"fields":[{"id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","name":"Priority","options":["High"]}],"views":[]}`
				case "link":
					fields = fmt.Sprintf(`,"linkRepositoryId":%q`, secondary)
				case "unlink":
					fields = fmt.Sprintf(`,"unlinkRepositoryId":%q`, rid)
				case "progress", "archive":
					call(t, creator, http.MethodPost, path+"/items", fmt.Sprintf(`{"sourceType":"issue","sourceId":%q,"expectedVersion":1}`, localIssue.ID), "", http.StatusOK, &p)
					var page publicapi.ProjectItemPage
					call(t, creator, http.MethodGet, path+"/items", "", "", http.StatusOK, &page)
					if len(page.Items) != 1 {
						t.Fatalf("no progress target: %+v", page)
					}
					fields = fmt.Sprintf(`,"itemProgress":{"itemId":%q,"status":"done"}`, page.Items[0].Id)
					if action == "archive" {
						fields = fmt.Sprintf(`,"itemProgress":{"itemId":%q,"status":"todo","archived":true}`, page.Items[0].Id)
					}
				}
				payload := func(v int64) string {
					return fmt.Sprintf(`{"title":"Test Project","body":%q,"expectedVersion":%d%s}`, body, v, fields)
				}
				before := snapshot(t, p.Id)
				projectRef := root.Collection("organizations").Doc(org).Collection("projects").Doc(p.Id)
				changes := len(documents(t, projectRef.Collection("changes")))
				if action != "link" {
					call(t, reader, http.MethodPatch, path, payload(p.Version), "", http.StatusForbidden, nil)
				}
				call(t, foreignActor, http.MethodPatch, path, payload(p.Version), "", http.StatusNotFound, nil)
				if action == "link" {
					call(t, creator, http.MethodPatch, path, strings.Replace(payload(p.Version), secondary, foreignRID, 1), "", http.StatusNotFound, nil)
					if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, secondary, creator, ""); err != nil {
						t.Fatal(err)
					}
					call(t, creator, http.MethodPatch, path, payload(p.Version), "", http.StatusNotFound, nil)
					if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, secondary, creator, "read"); err != nil {
						t.Fatal(err)
					}
				}
				if action == "progress" || action == "archive" {
					setRole(t, creator, "")
					call(t, creator, http.MethodPatch, path, payload(p.Version), "", http.StatusNotFound, nil)
					unchanged(t, p.Id, before)
					setRole(t, creator, "write")
				}
				setMember(t, creator, "removed")
				call(t, creator, http.MethodPatch, path, payload(p.Version), "", http.StatusNotFound, nil)
				setMember(t, creator, "active")
				unchanged(t, p.Id, before)
				if len(documents(t, projectRef.Collection("changes"))) != changes {
					t.Fatal("denied update wrote a change record")
				}
				var updated publicapi.Project
				call(t, creator, http.MethodPatch, path, payload(p.Version), "", http.StatusOK, &updated)
				if updated.Version != p.Version+1 || updated.CreatorId != creator || updated.OwnerId == nil || *updated.OwnerId != org || len(documents(t, projectRef.Collection("changes"))) != changes+1 {
					t.Fatalf("update failed to advance the project and history together: %+v", updated)
				}
				switch action {
				case "body":
					if updated.Body != body || updated.DefaultRepositoryId == nil || *updated.DefaultRepositoryId != rid {
						t.Fatal("description update changed the source")
					}
				case "settings":
					if updated.Settings == nil || len(updated.Settings.Fields) != 1 || updated.Settings.Fields[0].Name != "Priority" {
						t.Fatalf("unexpected settings: %+v", updated.Settings)
					}
				case "link", "unlink":
					want := 0
					if action == "link" {
						want = 2
					}
					if updated.LinkedRepositoryIds == nil || len(*updated.LinkedRepositoryIds) != want {
						t.Fatalf("incorrect link result: %+v", updated)
					}
				case "progress", "archive":
					var page publicapi.ProjectItemPage
					call(t, creator, http.MethodGet, path+"/items", "", "", http.StatusOK, &page)
					wantStatus := publicapi.ProjectItemStatus("done")
					if action == "archive" {
						wantStatus = "todo"
					}
					if len(page.Items) != 1 || page.Items[0].Archived != (action == "archive") || page.Items[0].ItemStatus != wantStatus || page.Items[0].SourceState != "open" {
						t.Fatalf("local progress changed the source state or did not persist: %+v", page)
					}
				}
				stable := snapshot(t, p.Id)
				call(t, creator, http.MethodPatch, path, payload(p.Version), "", http.StatusConflict, nil)
				unchanged(t, p.Id, stable)
			})
		}
	})

	const kind = "items"
	t.Run(kind, func(t *testing.T) {
		payload := func(id string, version int64) string {
			return fmt.Sprintf(`{"sourceType":"issue","sourceId":%q,"expectedVersion":%d}`, id, version)
		}
		seed := func(t *testing.T, key string) (string, string) {
			t.Helper()
			p := create(t, key+"-"+kind)
			path := base + "/" + p.Id + "/" + kind
			call(t, creator, http.MethodPost, path, payload(localIssue.ID, p.Version), "", http.StatusOK, nil)
			return p.Id, path
		}
		t.Run("add", func(t *testing.T) {
			p := create(t, "project-test-add-"+kind)
			path := base + "/" + p.Id + "/" + kind
			before := snapshot(t, p.Id)
			body := payload(localIssue.ID, p.Version)
			call(t, reader, http.MethodPost, path, body, "", http.StatusForbidden, nil)
			call(t, foreignActor, http.MethodPost, path, body, "", http.StatusNotFound, nil)
			call(t, creator, http.MethodPost, path, payload(foreignIssue.ID, p.Version), "", http.StatusBadRequest, nil)
			setRole(t, creator, "")
			call(t, creator, http.MethodPost, path, body, "", http.StatusNotFound, nil)
			unchanged(t, p.Id, before)
			setRole(t, creator, "write")
			var updated publicapi.Project
			call(t, creator, http.MethodPost, path, body, "", http.StatusOK, &updated)
			if updated.Version != 2 || len(snapshot(t, p.Id)) != len(before)+1 {
				t.Fatalf("add should create one reference and advance the Project: %+v", updated)
			}
			stable := snapshot(t, p.Id)
			want := http.StatusOK
			call(t, creator, http.MethodPost, path, body, "", want, nil)
			unchanged(t, p.Id, stable)
		})
		t.Run("list", func(t *testing.T) {
			pid, path := seed(t, "project-test-list")
			before := snapshot(t, pid)
			var page struct {
				Items []struct {
					Id, Title, SourceTitle string
					SourceUnavailable      bool
				}
			}
			call(t, reader, http.MethodGet, path, "", "", http.StatusOK, &page)
			if len(page.Items) != 1 || page.Items[0].Title != "Assigned issue" && page.Items[0].SourceTitle != "Assigned issue" {
				t.Fatalf("unexpected list: %+v", page)
			}
			call(t, foreignActor, http.MethodGet, path, "", "", http.StatusNotFound, nil)
			call(t, foreignActor, http.MethodGet, foreignBase+"/"+pid+"/"+kind, "", "", http.StatusNotFound, nil)
			setRole(t, reader, "")

			call(t, reader, http.MethodGet, path, "", "", http.StatusOK, &page)
			if len(page.Items) != 0 {
				t.Fatalf("source permission loss must redact the projection: %+v", page)
			}
			setRole(t, reader, "read")
			setMember(t, reader, "removed")
			call(t, reader, http.MethodGet, path, "", "", http.StatusNotFound, nil)
			setMember(t, reader, "active")
			unchanged(t, pid, before)
		})
		t.Run("remove", func(t *testing.T) {
			pid, path := seed(t, "project-test-remove")
			var page struct{ Items []struct{ Id string } }
			call(t, creator, http.MethodGet, path, "", "", http.StatusOK, &page)
			if len(page.Items) != 1 {
				t.Fatalf("no removal target: %+v", page)
			}
			before := snapshot(t, pid)
			remove := path + "/" + page.Items[0].Id + "?expectedVersion="
			call(t, reader, http.MethodDelete, remove+"2", "", "", http.StatusForbidden, nil)
			call(t, foreignActor, http.MethodDelete, remove+"2", "", "", http.StatusNotFound, nil)
			call(t, creator, http.MethodDelete, remove+"1", "", "", http.StatusConflict, nil)
			unchanged(t, pid, before)
			setRole(t, creator, "")
			var updated publicapi.Project
			call(t, creator, http.MethodDelete, remove+"2", "", "", http.StatusOK, &updated)
			if updated.Version != 3 || len(snapshot(t, pid)) != len(before)-1 {
				t.Fatalf("remove should delete only the reference and advance the Project: %+v", updated)
			}
			setRole(t, creator, "write")
		})
	})

	t.Run("inspections", func(t *testing.T) {
		seed := func(t *testing.T, key string) (string, string) {
			t.Helper()
			p := create(t, key)
			path := base + "/" + p.Id + "/items"
			call(t, creator, http.MethodPost, path, fmt.Sprintf(`{"sourceType":"object","sourceId":%q,"expectedVersion":1}`, work.ID), "", http.StatusOK, nil)
			var page publicapi.ProjectItemPage
			call(t, creator, http.MethodGet, path, "", "", http.StatusOK, &page)
			if len(page.Items) != 1 {
				t.Fatalf("missing inspection target: %+v", page)
			}
			return p.Id, path + "/" + page.Items[0].Id
		}
		const note = `{"note":"Ready for inspection"}`
		t.Run("submit", func(t *testing.T) {
			pid, item := seed(t, "project-inspection-submit")
			inspection := item + "/inspection-submissions"
			before := snapshot(t, pid)
			call(t, foreignActor, http.MethodPost, inspection, note, "", http.StatusNotFound, nil)
			setRole(t, reader, "")
			call(t, reader, http.MethodPost, inspection, note, "", http.StatusNotFound, nil)
			unchanged(t, pid, before)
			setRole(t, reader, "read")
			var first, replay publicapi.InspectionSubmission
			call(t, reader, http.MethodPost, inspection, note, "", http.StatusOK, &first)
			stable := snapshot(t, pid)
			call(t, reader, http.MethodPost, inspection, note, "", http.StatusOK, &replay)
			if first.Id == "" || first.Id != replay.Id || first.SubmittedBy != reader || first.Status != "pending" || len(stable) != len(before)+1 {
				t.Fatalf("invalid submission or replay: %+v %+v", first, replay)
			}
			call(t, reader, http.MethodPost, inspection, `{"note":"Conflicting"}`, "", http.StatusConflict, nil)
			call(t, creator, http.MethodDelete, item+"?expectedVersion=2", "", "", http.StatusConflict, nil)
			setRole(t, reader, "")
			call(t, reader, http.MethodPost, inspection, note, "", http.StatusNotFound, nil)
			setRole(t, reader, "read")
			unchanged(t, pid, stable)
		})
		t.Run("history", func(t *testing.T) {
			pid, item := seed(t, "project-inspection-history")
			inspection := item + "/inspection-submissions"
			call(t, reader, http.MethodPost, inspection, note, "", http.StatusOK, nil)
			before := snapshot(t, pid)
			var saved []publicapi.InspectionSubmission
			call(t, creator, http.MethodGet, inspection, "", "", http.StatusOK, &saved)
			if len(saved) != 1 || saved[0].SourceId != work.ID {
				t.Fatalf("unexpected inspection history: %+v", saved)
			}
			call(t, foreignActor, http.MethodGet, inspection, "", "", http.StatusNotFound, nil)
			setRole(t, reader, "")
			call(t, reader, http.MethodGet, inspection, "", "", http.StatusNotFound, nil)
			setRole(t, reader, "read")
			setMember(t, reader, "removed")
			call(t, reader, http.MethodGet, inspection, "", "", http.StatusNotFound, nil)
			setMember(t, reader, "active")
			unchanged(t, pid, before)
		})
	})
}
