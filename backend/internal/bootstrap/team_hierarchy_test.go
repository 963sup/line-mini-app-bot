package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"github.com/google/uuid"
)

func TestOrganizationTeamHierarchy(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-organization-team-hierarchy")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	owner, foreign, member := uuid.NewString(), uuid.NewString(), uuid.NewString()
	seedRepositoryTestAccounts(t, db, owner, foreign, member)
	active := identitycomposition.ActiveAccountLookup(db)
	memberships := newMembershipStore(db, root.ID, active)
	organizations := orgcomposition.New(db, root.ID, orgcomposition.Dependencies{
		ActiveAccount: active, OpenOrganization: membershipdb.OpenOrganization,
		FormalRoster: membershipdb.OrganizationRoster, OrganizationMember: memberships.OrganizationMember,
	})
	createOrganization := func(actor string) string {
		t.Helper()
		id, err := organizations.Create(ctx, actor, "Organization")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	org, otherOrg := createOrganization(owner), createOrganization(foreign)
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return membershipdb.OpenOrganization(tx, root, org, member)
	}); err != nil {
		t.Fatal(err)
	}
	teams := teamcomposition.New(db, root.ID, teamcomposition.Dependencies{
		OrganizationOwner: organizations.FormalOwners, OrganizationMember: memberships.OrganizationMember, ActiveAccount: active,
	})
	mux := http.NewServeMux()
	teamcomposition.Register(mux, identitycomposition.NewAuthenticator(root.ID, "", nil), nil, teams, nil)
	newTeam := func(scope, manager string, disabled bool) string {
		t.Helper()
		id := uuid.NewString()
		_, err := root.Collection("teams").Doc(id).Create(ctx, map[string]any{"managementScope": scope, "managementId": manager, "status": "ACTIVE", "disabled": disabled})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	a, b, c := newTeam("organization", org, false), newTeam("organization", org, false), newTeam("organization", org, false)
	x, y := newTeam("organization", org, false), newTeam("organization", org, false)
	foreignTeam := newTeam("organization", otherOrg, false)
	enterpriseTeam := newTeam("enterprise", uuid.NewString(), false)
	disabledTeam := newTeam("organization", org, true)

	request := func(actor, method, path, payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req.WithContext(authentication.WithPrincipal(ctx, authentication.Principal{ID: actor})))
		return rec
	}
	parentPath := func(id string) string { return "/api/v1/teams/" + id + "/parent" }
	put := func(actor, child, parent string) *httptest.ResponseRecorder {
		return request(actor, http.MethodPut, parentPath(child), `{"parentTeamId":"`+parent+`"}`)
	}
	check := func(res *httptest.ResponseRecorder, status int) {
		t.Helper()
		if res.Code != status {
			t.Fatalf("got %d: %s, want %d", res.Code, res.Body, status)
		}
	}
	ancestors := func(id string, expected ...string) {
		t.Helper()
		rec := request(owner, http.MethodGet, "/api/v1/teams/"+id+"/ancestors", "")
		check(rec, http.StatusOK)
		var body publicapi.TeamAncestors
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.TeamIds == nil || !slices.Equal(body.TeamIds, expected) {
			t.Fatalf("ancestors of %s: %s (%v), want %v", id, rec.Body, err, expected)
		}
	}
	topology := func(version int64) {
		t.Helper()
		state, err := root.Collection("teamTopologies").Doc(org).Get(ctx)
		if err != nil || state.Data()["version"] != version {
			t.Fatalf("topology version got %v (%v), want %d", state, err, version)
		}
	}

	check(put(owner, b, a), http.StatusNoContent)
	check(put(owner, c, b), http.StatusNoContent)
	ancestors(c, b, a)
	check(put(owner, c, b), http.StatusNoContent)
	check(put(owner, a, c), http.StatusConflict)
	check(put(owner, a, a), http.StatusConflict)
	check(put(owner, a, foreignTeam), http.StatusNotFound)
	check(put(owner, a, enterpriseTeam), http.StatusNotFound)
	check(put(owner, a, disabledTeam), http.StatusNotFound)
	check(put(foreign, a, c), http.StatusNotFound)
	check(put(member, c, a), http.StatusNotFound)
	check(request(foreign, http.MethodGet, "/api/v1/teams/"+c+"/ancestors", ""), http.StatusNotFound)
	check(request(member, http.MethodGet, "/api/v1/teams/"+c+"/ancestors", ""), http.StatusOK)
	if _, err := db.Collection("users").Doc(member).Update(ctx, []firestore.Update{{Path: "state", Value: "disabled"}}); err != nil {
		t.Fatal(err)
	}
	check(request(member, http.MethodGet, "/api/v1/teams/"+c+"/ancestors", ""), http.StatusNotFound)
	topology(2)

	ready, done := make(chan struct{}), make(chan int, 2)
	go func() {
		<-ready
		done <- put(owner, x, y).Code
	}()
	go func() {
		<-ready
		done <- put(owner, y, x).Code
	}()
	close(ready)
	results := []int{<-done, <-done}
	slices.Sort(results)
	if !slices.Equal(results, []int{http.StatusNoContent, http.StatusConflict}) {
		t.Fatalf("concurrent inverse moves returned %v", results)
	}
	topology(3)

	check(request(owner, http.MethodDelete, parentPath(b), ""), http.StatusNoContent)
	ancestors(a)
	ancestors(c, b)
	topology(4)
}
