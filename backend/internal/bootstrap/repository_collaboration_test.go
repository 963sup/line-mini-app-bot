package bootstrap

import (
	"context"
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
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRepositoryCollaborationHTTPAuthorization(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-repo-collaboration-http")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	accounts := identitycomposition.NewLINEAccounts(db, "123")
	subjects := map[string]string{}
	ids := map[string]string{}
	for _, user := range []string{"owner", "successor", "guest", "other", "historical-admin", "disabled"} {
		subjects[user] = "U" + strings.ReplaceAll(uuid.NewString(), "-", "")
		ids[user], err = accounts.Resolve(ctx, subjects[user])
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Collection("users").Doc(ids["disabled"]).Update(ctx, []firestore.Update{{Path: "state", Value: "disabled"}}); err != nil {
		t.Fatal(err)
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
	sessions := identitycomposition.NewSessions(db, "https://access.line.me", "123", "11")
	auth.BindAccounts(accounts.Resolve, sessions)
	members := newMembershipStore(db, root.ID)
	owners := orgcomposition.New(db, root.ID, orgcomposition.Dependencies{
		OpenOrganization: membershipdb.OpenOrganization, OrganizationMember: members.OrganizationMember,
		ParentIDs: membershipdb.ParentIDs,
	})
	org, err := owners.Create(ctx, ids["owner"], "Collaboration")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return membershipdb.OpenOrganization(tx, root, org, ids["successor"])
	}); err != nil {
		t.Fatal(err)
	}
	repos, err := newRepositories(true, func() (*firestore.Client, error) { return db, nil }, root.ID, owners, nil)
	if err != nil {
		t.Fatal(err)
	}
	const repositoryID = "cafecafecafecafecafecafecafecafe"
	const personalID = "00010001000100010001000100010001"
	const otherID = "00020002000200020002000200020002"
	for _, item := range []struct{ id, actor, kind, owner string }{
		{repositoryID, ids["owner"], "ORGANIZATION", org},
		{personalID, ids["owner"], "USER", ids["owner"]},
		{otherID, ids["other"], "USER", ids["other"]},
	} {
		if err := repos.CreateRepository(ctx, item.actor, item.id, "Repository", item.kind, item.owner, "fixture-"+item.id); err != nil {
			t.Fatal(err)
		}
	}
	resource := root.Collection("repositories").Doc(repositoryID)
	legacy := resource.Collection("collaborations").Doc(firestorekey.Digest([]byte(ids["historical-admin"])))
	if _, err := legacy.Create(ctx, map[string]any{"actorId": ids["historical-admin"], "role": "admin"}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	auth.Register(mux)
	repocomposition.Register(mux, repos.Repositories, auth)
	repoPath := func(id string) string { return "/api/v1/repositories/" + id }
	path := repoPath(repositoryID) + "/collaborations"
	target := path + "/" + ids["guest"]
	grant := func(id, role, key string) string {
		return fmt.Sprintf(`{"userId":%q,"role":%q,"requestId":%q}`, id, role, key)
	}
	change := func(version, role, key string) string {
		return fmt.Sprintf(`{"expectedVersion":%q,"role":%q,"requestId":%q}`, version, role, key)
	}
	revoke := func(version, key string) string {
		return fmt.Sprintf(`{"expectedVersion":%q,"requestId":%q}`, version, key)
	}
	newKey := uuid.NewString
	send := func(actor, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if actor != "" {
			r.Header.Set("Authorization", "Bearer "+actor)
		}
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	call := func(t *testing.T, actor, method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := send(actor, method, path, body)
		if w.Code != want {
			t.Fatalf("%s %s as %q: got %d, want %d: %s", method, path, actor, w.Code, want, w.Body)
		}
		return w
	}
	list := func(t *testing.T, actor, path string) publicapi.RepositoryCollaborationPage {
		t.Helper()
		w := call(t, actor, "GET", path, "", 200)
		var page publicapi.RepositoryCollaborationPage
		if json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Items == nil || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected list %s / %s", w.Body, w.Header())
		}
		return page
	}
	record := func(t *testing.T, user string) publicapi.RepositoryCollaboration {
		t.Helper()
		for _, item := range list(t, "owner", path).Items {
			if item.UserId == ids[user] {
				return item
			}
		}
		t.Fatalf("no grant for %s", user)
		return publicapi.RepositoryCollaboration{}
	}
	snapshot := func(t *testing.T) map[string]time.Time {
		t.Helper()
		out := map[string]time.Time{}
		for _, collection := range []*firestore.CollectionRef{
			resource.Collection("collaborations"), resource.Collection("collaborationAudits"),
			root.Collection("repositoryUsers").Doc(firestorekey.Digest([]byte(ids["guest"]))).Collection("repositories"),
			root.Collection("repositories"),
		} {
			docs, err := collection.Documents(ctx).GetAll()
			if err != nil {
				t.Fatal(err)
			}
			for _, doc := range docs {
				out[doc.Ref.Path] = doc.UpdateTime
			}
		}
		return out
	}
	assertUnchanged := func(t *testing.T, before map[string]time.Time) {
		t.Helper()
		if !maps.Equal(before, snapshot(t)) {
			t.Fatal("rejected or replayed request changed a grant, audit, index or repository")
		}
	}
	assertAudit := func(t *testing.T, key, action, before, after, version string) {
		t.Helper()
		audit, err := resource.Collection("collaborationAudits").Doc(firestorekey.Encode(ids["owner"], key)).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		row := audit.Data()
		update, ok := row["change"].(map[string]any)
		if !ok || row["actorId"] != ids["owner"] || row["beforeRole"] != before || row["newVersion"] != version ||
			update["targetUserId"] != ids["guest"] || update["role"] != after || update["action"] != action || update["requestId"] != key {
			t.Fatalf("unexpected audit: %v", row)
		}
		if stamp, ok := row["committedAt"].(time.Time); !ok || stamp.IsZero() {
			t.Fatalf("audit has no commit time: %v", row)
		}
	}
	grantKey, changeKey, revokeKey := newKey(), newKey(), newKey()
	var first, second publicapi.RepositoryCollaboration
	t.Run("grant", func(t *testing.T) {
		before := snapshot(t)
		for _, tc := range []struct {
			name, actor, scope, body string
			want                     int
		}{
			{"anonymous", "", path, grant(ids["guest"], "write", newKey()), 401},
			{"member alone", "successor", path, grant(ids["guest"], "write", newKey()), 404},
			{"legacy admin", "historical-admin", path, grant(ids["guest"], "write", newKey()), 404},
			{"different resource", "owner", repoPath(otherID) + "/collaborations", grant(ids["guest"], "write", newKey()), 404},
			{"formal owner is not a grant", "owner", path, grant(ids["owner"], "write", newKey()), 400},
			{"unknown account", "owner", path, grant(newKey(), "write", newKey()), 400},
			{"disabled account", "owner", path, grant(ids["disabled"], "write", newKey()), 400},
			{"admin escalation", "owner", path, grant(ids["guest"], "admin", newKey()), 400},
			{"personal role limit", "owner", repoPath(personalID) + "/collaborations", grant(ids["guest"], "read", newKey()), 400},
		} {
			t.Run(tc.name, func(t *testing.T) { call(t, tc.actor, "POST", tc.scope, tc.body, tc.want) })
		}
		assertUnchanged(t, before)
		call(t, "guest", "GET", repoPath(repositoryID), "", 404)
		body := grant(ids["guest"], "read", grantKey)
		call(t, "owner", "POST", path, body, 204)
		first = record(t, "guest")
		if first.Role != "read" || first.Version == "legacy" {
			t.Fatalf("grant missing role or version: %+v", first)
		}
		assertAudit(t, grantKey, "grant", "", "read", first.Version)
		now := snapshot(t)
		call(t, "owner", "POST", path, body, 204)
		call(t, "owner", "POST", path, grant(ids["guest"], "write", grantKey), 409)
		call(t, "owner", "POST", path, grant(ids["guest"], "read", newKey()), 409)
		assertUnchanged(t, now)
		call(t, "guest", "GET", repoPath(repositoryID), "", 200)
		index := root.Collection("repositoryUsers").Doc(firestorekey.Digest([]byte(ids["guest"]))).Collection("repositories").Doc(repositoryID)
		doc, err := index.Get(ctx)
		if err != nil || doc.Data()["repositoryId"] != repositoryID {
			t.Fatalf("grant index not committed: %v %v", doc, err)
		}
		call(t, "owner", "POST", repoPath(personalID)+"/collaborations", grant(ids["guest"], "write", newKey()), 204)
	})
	t.Run("query", func(t *testing.T) {
		before := snapshot(t)
		items := list(t, "owner", path).Items
		admin := record(t, "historical-admin")
		if len(items) != 2 || admin.Role != "admin" || admin.Version != "legacy" {
			t.Fatalf("query returned unexpected explicit grants: %+v", items)
		}
		for _, actor := range []string{"successor", "guest", "historical-admin", "other"} {
			call(t, actor, "GET", path, "", 404)
		}
		call(t, "", "GET", path, "", 401)
		call(t, "owner", "GET", repoPath(otherID)+"/collaborations", "", 404)
		call(t, "owner", "GET", path+"?cursor=wrong", "", 400)
		other := list(t, "other", repoPath(otherID)+"/collaborations")
		if len(other.Items) != 0 {
			t.Fatalf("cross-repository grants: %+v", other)
		}
		assertUnchanged(t, before)
	})
	t.Run("change_role", func(t *testing.T) {
		before := snapshot(t)
		body := change(first.Version, "write", changeKey)
		call(t, "", "PATCH", target, body, 401)
		call(t, "guest", "PATCH", target, body, 404)
		call(t, "historical-admin", "PATCH", target, body, 404)
		call(t, "owner", "PATCH", repoPath(otherID)+"/collaborations/"+ids["guest"], body, 404)
		call(t, "owner", "PATCH", target, change(first.Version, "admin", newKey()), 400)
		call(t, "owner", "PATCH", target, change("legacy", "write", newKey()), 409)
		assertUnchanged(t, before)
		call(t, "owner", "PATCH", target, body, 204)
		second = record(t, "guest")
		if second.Role != "write" || second.Version == first.Version {
			t.Fatalf("role or version was not changed: %+v", second)
		}
		assertAudit(t, changeKey, "change_role", "read", "write", second.Version)
		now := snapshot(t)
		call(t, "owner", "PATCH", target, body, 204)
		call(t, "owner", "PATCH", target, change(first.Version, "triage", newKey()), 409)
		assertUnchanged(t, now)
	})
	t.Run("revoke", func(t *testing.T) {
		before := snapshot(t)
		body := revoke(second.Version, revokeKey)
		call(t, "", "POST", target+"/revoke", body, 401)
		call(t, "guest", "POST", target+"/revoke", body, 404)
		call(t, "historical-admin", "POST", target+"/revoke", body, 404)
		call(t, "owner", "POST", repoPath(otherID)+"/collaborations/"+ids["guest"]+"/revoke", body, 404)
		call(t, "owner", "POST", target+"/revoke", revoke(first.Version, newKey()), 409)
		assertUnchanged(t, before)
		call(t, "owner", "POST", target+"/revoke", body, 204)
		assertAudit(t, revokeKey, "revoke", "write", "", "")
		doc := resource.Collection("collaborations").Doc(firestorekey.Digest([]byte(ids["guest"])))
		if _, err := doc.Get(ctx); status.Code(err) != codes.NotFound {
			t.Fatalf("revoked grant present: %v", err)
		}
		call(t, "guest", "GET", repoPath(repositoryID), "", 404)
		call(t, "guest", "GET", repoPath(personalID), "", 200)
		now := snapshot(t)
		call(t, "owner", "POST", target+"/revoke", body, 204)
		assertUnchanged(t, now)
		call(t, "owner", "POST", path, grant(ids["guest"], "triage", newKey()), 204)
		now = snapshot(t)
		call(t, "owner", "POST", target+"/revoke", body, 204)
		call(t, "owner", "POST", target+"/revoke", revoke(second.Version, newKey()), 409)
		assertUnchanged(t, now)
	})
	t.Run("parallel_role_changes", func(t *testing.T) {
		before := record(t, "guest")
		type result struct {
			key, role string
			code      int
		}
		results := make(chan result, 2)
		for _, role := range []string{"read", "maintain"} {
			key := newKey()
			go func() {
				res := send("owner", "PATCH", target, change(before.Version, role, key))
				results <- result{key, role, res.Code}
			}()
		}
		a, b := <-results, <-results
		if a.code != 204 {
			a, b = b, a
		}
		if a.code != 204 || b.code != 409 {
			t.Fatalf("parallel changes: %+v %+v", a, b)
		}
		after := record(t, "guest")
		if string(after.Role) != a.role || after.Version == before.Version {
			t.Fatalf("wrong parallel result: %+v", after)
		}
		assertAudit(t, a.key, "change_role", string(before.Role), a.role, after.Version)
		if _, err := resource.Collection("collaborationAudits").Doc(firestorekey.Encode(ids["owner"], b.key)).Get(ctx); status.Code(err) != codes.NotFound {
			t.Fatalf("lost update left an audit: %v", err)
		}
	})
	t.Run("inactive_and_transferred_owner", func(t *testing.T) {
		requests := []struct{ method, path, body string }{
			{"GET", path, ""},
			{"POST", path, grant(ids["guest"], "read", grantKey)},
			{"PATCH", target, change(first.Version, "write", changeKey)},
			{"POST", target + "/revoke", revoke(second.Version, newKey())},
		}
		setStatus := func(value string) {
			t.Helper()
			if _, err := resource.Update(ctx, []firestore.Update{{Path: "status", Value: value}}); err != nil {
				t.Fatal(err)
			}
		}
		setStatus("INACTIVE")
		before := snapshot(t)
		for _, req := range requests {
			call(t, "owner", req.method, req.path, req.body, 404)
		}
		assertUnchanged(t, before)
		setStatus("ACTIVE")
		state := root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", org))
		if _, err := state.Update(ctx, []firestore.Update{{Path: "ownerUserIds", Value: []string{ids["successor"]}}, {Path: "membershipOwnerVersion", Value: 2}}); err != nil {
			t.Fatal(err)
		}
		before = snapshot(t)
		requests[3].body = revoke(second.Version, revokeKey)
		for _, req := range requests {
			call(t, "owner", req.method, req.path, req.body, 404)
		}
		assertUnchanged(t, before)
		call(t, "successor", "GET", repoPath(repositoryID), "", 200)
		if len(list(t, "successor", path).Items) != 2 {
			t.Fatal("new owner cannot see existing grants")
		}
	})
	t.Run("query_pagination_and_insecure_cookie_write", func(t *testing.T) {
		personal := repoPath(personalID) + "/collaborations"
		batch := db.Batch()
		for range 50 {
			id := newKey()
			ref := root.Collection("repositories").Doc(personalID).Collection("collaborations").Doc(firestorekey.Digest([]byte(id)))
			batch.Create(ref, map[string]any{"actorId": id, "role": "write"})
		}
		if _, err := batch.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		p1 := list(t, "owner", personal)
		if len(p1.Items) != 50 || p1.NextCursor == nil {
			t.Fatalf("first page: %d %v", len(p1.Items), p1.NextCursor)
		}
		query := "?cursor=" + url.QueryEscape(*p1.NextCursor)
		p2 := list(t, "owner", personal+query)
		if len(p2.Items) != 1 || p2.NextCursor != nil {
			t.Fatalf("second page: %d %v", len(p2.Items), p2.NextCursor)
		}
		for _, row := range p1.Items {
			if row.UserId == p2.Items[0].UserId {
				t.Fatal("duplicate collaborator across pages")
			}
		}
		call(t, "successor", "GET", path+query, "", 400)
		login := httptest.NewRequest("POST", "/api/v1/session", strings.NewReader("{}"))
		login.Header.Set("Origin", "https://"+login.Host)
		login.Header.Set("Content-Type", "application/json")
		login.Header.Set("Authorization", "Bearer owner")
		session := httptest.NewRecorder()
		mux.ServeHTTP(session, login)
		var tokens struct {
			CSRF string `json:"csrfToken"`
		}
		cookies := session.Result().Cookies()
		if session.Code != 200 || len(cookies) != 1 || json.Unmarshal(session.Body.Bytes(), &tokens) != nil || tokens.CSRF == "" {
			t.Fatalf("missing session: %d %s", session.Code, session.Body)
		}
		body := grant(ids["other"], "write", newKey())
		for _, tc := range []struct {
			csrf string
			want int
		}{{"", 403}, {tokens.CSRF, 204}} {
			w := httptest.NewRecorder()
			r := httptest.NewRequest("POST", personal, strings.NewReader(body))
			r.Header.Set("Origin", "https://"+r.Host)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-CSRF-Token", tc.csrf)
			r.AddCookie(cookies[0])
			mux.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("cookie write: got %d, want %d: %s", w.Code, tc.want, w.Body)
			}
		}
	})
}
