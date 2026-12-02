package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	enterprisecomposition "github.com/963sup/line-mini-app-bot/internal/business/enterprise/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	teampolicy "github.com/963sup/line-mini-app-bot/internal/business/team"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func TestTeamMemberHTTPRechecksRevokedParentQualification(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-team-members-http")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	root := db.Collection("channels").NewDoc()
	const (
		enterprise = "11111111-1111-4111-8111-111111111111"
		team       = "22222222-2222-4222-8222-222222222222"
		owner      = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		maintainer = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		target     = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	)
	if _, err := root.Collection("enterprises").Doc(enterprise).Set(ctx, map[string]any{"name": "test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Collection("teams").Doc(team).Set(ctx, map[string]any{
		"status": "ACTIVE", "managementScope": "enterprise", "managementId": enterprise,
	}); err != nil {
		t.Fatal(err)
	}
	parentRef := func(user string) *firestore.DocumentRef {
		return root.Collection("memberships").Doc(firestorekey.Encode("enterprise", enterprise, user))
	}
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := membershipdb.OpenEnterprise(tx, root, enterprise, owner); err != nil {
			return err
		}
		for _, user := range []string{maintainer, target} {
			if err := tx.Create(parentRef(user), map[string]any{
				"userId": user, "resourceType": "enterprise", "resourceId": enterprise,
				"role": "member", "status": "active", "version": 1, "generation": 1,
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	store := membershipdb.New(db, root.ID, membershipdb.ResourceReaders{EnterpriseScope: enterprisecomposition.MembershipScope, TeamParent: teamcomposition.MembershipParent})
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return store.OpenTeamMembership(tx, root, team, "enterprise", enterprise, owner, maintainer)
	}); err != nil {
		t.Fatal(err)
	}
	muxFor := func(actor string) *http.ServeMux {
		mux := http.NewServeMux()
		membershipdb.RegisterHTTP(mux, repositoryTestActor(actor), store, nil, teampolicy.CanManageMember)
		return mux
	}
	path := "/api/v1/teams/" + team + "/members"
	request := func(t *testing.T, mux *http.ServeMux, method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, res.Code, want, res.Body)
		}
		return res
	}
	maintainerMux := muxFor(maintainer)
	request(t, maintainerMux, http.MethodGet, path, "", http.StatusOK)
	grant := `{"role":"member","expectedVersion":0,"requestId":"33333333-3333-4333-8333-333333333333"}`
	request(t, maintainerMux, http.MethodPut, path+"/"+target, grant, http.StatusNoContent)
	ownerMux := muxFor(owner)
	testRole := func(role string, version int, suffix int) string {
		return fmt.Sprintf(`{"role":%q,"expectedVersion":%d,"requestId":"44444444-4444-4444-8444-%012d"}`, role, version, suffix)
	}
	snapshot := func(t *testing.T) map[string]time.Time {
		t.Helper()
		versions := make(map[string]time.Time)
		for _, name := range []string{"memberships", "membershipAudits"} {
			docs, err := root.Collection(name).Documents(ctx).GetAll()
			if err != nil {
				t.Fatal(err)
			}
			for _, doc := range docs {
				versions[doc.Ref.Path] = doc.UpdateTime
			}
		}
		return versions
	}
	t.Run("revoked_capability_before_receipt", func(t *testing.T) {
		changed := strings.Replace(grant, `"expectedVersion":0`, `"expectedVersion":1`, 1)
		request(t, maintainerMux, http.MethodPut, path+"/"+target, changed, http.StatusConflict)
		request(t, ownerMux, http.MethodPut, path+"/"+maintainer, testRole("member", 1, 1), http.StatusNoContent)
		before := snapshot(t)
		request(t, maintainerMux, http.MethodPut, path+"/"+target, grant, http.StatusNotFound)
		request(t, maintainerMux, http.MethodPut, path+"/"+target, changed, http.StatusNotFound)
		if !maps.Equal(before, snapshot(t)) {
			t.Fatal("denied replay changed commitments or membership")
		}
		request(t, ownerMux, http.MethodPut, path+"/"+maintainer, testRole("maintainer", 2, 2), http.StatusNoContent)
	})
	if _, err := parentRef(maintainer).Update(ctx, []firestore.Update{{Path: "status", Value: "removed"}}); err != nil {
		t.Fatal(err)
	}
	request(t, maintainerMux, http.MethodGet, path, "", http.StatusNotFound)
	request(t, maintainerMux, http.MethodPut, path+"/"+target, grant, http.StatusNotFound)
	remove := `{"role":"removed","expectedVersion":1,"requestId":"44444444-4444-4444-8444-444444444444"}`
	request(t, maintainerMux, http.MethodPut, path+"/"+target, remove, http.StatusNotFound)
	const foreign = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	t.Run("list", func(t *testing.T) {
		before := snapshot(t)
		rosterResponse := request(t, ownerMux, http.MethodGet, path, "", http.StatusOK)
		var roster publicapi.TeamRoster
		if err := json.Unmarshal(rosterResponse.Body.Bytes(), &roster); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, member := range roster.Members {
			if member.UserId != nil && *member.UserId == target && member.Active && member.Role == "member" && member.Version == 1 {
				found = true
			}
		}
		if !found || !roster.CanManageMembers || !roster.CanManageMaintainers {
			t.Fatalf("owner lost management or target changed after denial: %s", rosterResponse.Body)
		}
		memberResponse := request(t, muxFor(target), http.MethodGet, path, "", http.StatusOK)
		roster = publicapi.TeamRoster{}
		if err := json.Unmarshal(memberResponse.Body.Bytes(), &roster); err != nil || roster.CanManageMaintainers || roster.CanManageMembers || len(roster.Members) == 0 {
			t.Fatalf("invalid member roster: %s (%v)", memberResponse.Body, err)
		}
		for _, person := range roster.Members {
			if person.UserId != nil || !person.Active {
				t.Fatalf("non-manager received a private or inactive roster entry: %+v", person)
			}
		}
		request(t, muxFor(foreign), http.MethodGet, path, "", http.StatusNotFound)
		request(t, maintainerMux, http.MethodGet, path, "", http.StatusNotFound)
		if !maps.Equal(before, snapshot(t)) {
			t.Fatal("roster read wrote to the membership or receipt collections")
		}
	})
	for index, role := range []string{"member", "maintainer", "removed"} {
		t.Run(role, func(t *testing.T) {
			user := fmt.Sprintf("eeeeeeee-eeee-4eee-8eee-%012d", index)
			if _, err := parentRef(user).Set(ctx, map[string]any{"userId": user, "resourceType": "enterprise", "resourceId": enterprise, "role": "member", "status": "active", "version": 1, "generation": 1}); err != nil {
				t.Fatal(err)
			}
			initial := "member"
			if role == "member" {
				initial = "maintainer"
			}
			endpoint := path + "/" + user
			request(t, ownerMux, http.MethodPut, endpoint, testRole(initial, 0, 10+index), http.StatusNoContent)
			body := testRole(role, 1, 20+index)
			before := snapshot(t)
			request(t, muxFor(foreign), http.MethodPut, endpoint, body, http.StatusNotFound)
			request(t, muxFor(target), http.MethodPut, endpoint, body, http.StatusNotFound)
			request(t, maintainerMux, http.MethodPut, endpoint, body, http.StatusNotFound)
			if !maps.Equal(before, snapshot(t)) {
				t.Fatal("denied role change wrote a membership or receipt")
			}
			request(t, ownerMux, http.MethodPut, endpoint, body, http.StatusNoContent)
			stable := snapshot(t)
			ref := root.Collection("memberships").Doc(firestorekey.Encode("team", team, user))
			doc, err := ref.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			wantRole, state := role, "active"
			if role == "removed" {
				wantRole, state = initial, "removed"
			}
			if data := doc.Data(); data["role"] != wantRole || data["status"] != state || data["version"] != int64(2) || len(stable) != len(before)+1 {
				t.Fatalf("unexpected committed membership or audit: %v", data)
			}
			request(t, ownerMux, http.MethodPut, endpoint, body, http.StatusNoContent)
			request(t, ownerMux, http.MethodPut, endpoint, testRole(role, 1, 30+index), http.StatusConflict)
			if !maps.Equal(stable, snapshot(t)) {
				t.Fatal("replay or stale version changed membership or audit")
			}
		})
	}
}
