package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func TestOrganizationMultiOwnerGovernance(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-organization-owner-set")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	channel := db.Collection("channels").NewDoc()
	const first = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const second = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const reader = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	const invitee = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	accountState := func(user, state string) {
		t.Helper()
		if _, err := db.Collection("users").Doc(user).Set(ctx, map[string]string{"state": state}); err != nil {
			t.Fatal(err)
		}
	}
	for _, actor := range []string{first, second, reader, invitee} {
		accountState(actor, "active")
	}
	active := identitycomposition.ActiveAccountLookup(db)
	members := newMembershipStore(db, channel.ID, active)
	invites := members.InvitationsWithCode(func(_, event string) string { return event })
	orgs := orgcomposition.New(db, channel.ID, orgcomposition.Dependencies{
		ActiveAccount: active, FormalRoster: membershipdb.OrganizationRoster, OpenOrganization: membershipdb.OpenOrganization,
		OrganizationMember: members.OrganizationMember, ParentIDs: membershipdb.ParentIDs,
	})
	org, err := orgs.Create(ctx, first, "Shared ownership")
	if err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{second, reader} {
		if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			return membershipdb.OpenOrganization(tx, channel, org, actor)
		}); err != nil {
			t.Fatal(err)
		}
	}
	handle := publishInvitee(t, db, invitee)
	oldCode, err := invites.Invite(ctx, first, "original-code", org, handle)
	if err != nil {
		t.Fatal(err)
	}
	repos := newRepositoryRuntime(db, channel.ID, repositoryDependencies(db, channel.ID, orgs))
	repo := strings.Repeat("a", 32)
	if err := repos.CreateRepository(ctx, first, repo, "Preserved read", "ORGANIZATION", org, "fixture-"+repo); err != nil {
		t.Fatal(err)
	}
	if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, repo, reader, "read"); err != nil {
		t.Fatal(err)
	}
	muxes := map[string]*http.ServeMux{}
	for _, actor := range []string{first, second, reader} {
		mux := http.NewServeMux()
		auth := repositoryTestActor(actor)
		orgcomposition.Register(mux, auth, orgcomposition.ErrorResponses(), orgs)
		membershipdb.RegisterHTTP(mux, auth, members, invites, nil)
		repocomposition.Register(mux, repos.Repositories, auth)
		muxes[actor] = mux
	}
	send := func(actor, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "multi-owner-test")
		rec := httptest.NewRecorder()
		muxes[actor].ServeHTTP(rec, req)
		return rec
	}
	expect := func(actor, method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		rec := send(actor, method, path, body)
		if rec.Code != status {
			t.Fatalf("%s %s: want %d, got %d %s", method, path, status, rec.Code, rec.Body)
		}
		return rec
	}
	base := "/api/v1/organizations/" + org
	owners := base + "/owners"
	t.Run("governance reads reauthenticate before delivery", func(t *testing.T) {
		for _, tc := range []struct{ path, field string }{{"/api/v1/me/organization-context", "groups"}, {base + "/base-permission", "role"}, {owners, "owners"}} {
			t.Run(tc.field, func(t *testing.T) {
				actor := &deliveryActor{id: first}
				mux := http.NewServeMux()
				orgcomposition.Register(mux, actor, orgcomposition.ErrorResponses(), orgs)
				read := func() *httptest.ResponseRecorder {
					res := httptest.NewRecorder()
					mux.ServeHTTP(res, httptest.NewRequestWithContext(ctx, http.MethodGet, tc.path, nil))
					return res
				}
				res := read()
				if res.Code != 200 || !strings.Contains(res.Body.String(), fmt.Sprintf("%q:", tc.field)) {
					t.Fatalf("expected owner projection: %d %s", res.Code, res.Body)
				}
				actor.checks = 0
				actor.beforeDelivery = func() { actor.id = reader }
				res = read()
				var denied map[string]json.RawMessage
				if err := json.Unmarshal(res.Body.Bytes(), &denied); err != nil || res.Code != 403 || len(denied) != 1 || denied["error"] == nil {
					t.Fatalf("actor change exposed projection: %d %s", res.Code, res.Body)
				}
			})
		}
	})
	t.Run("organization context withholds changed projection", func(t *testing.T) {
		actor := &deliveryActor{id: first}
		mux := http.NewServeMux()
		orgcomposition.Register(mux, actor, orgcomposition.ErrorResponses(), orgs)
		doc := channel.Collection("organizations").Doc(org)
		setName := func(name string) {
			t.Helper()
			if _, err := doc.Update(ctx, []firestore.Update{{Path: "name", Value: name}}); err != nil {
				t.Fatal(err)
			}
		}
		actor.beforeDelivery = func() { setName("Renamed during delivery") }
		t.Cleanup(func() { setName("Shared ownership") })
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/me/organization-context", nil))
		var denied map[string]json.RawMessage
		if err := json.Unmarshal(res.Body.Bytes(), &denied); err != nil || res.Code != 404 || len(denied) != 1 || denied["error"] == nil {
			t.Fatalf("changed context delivered: %d %s", res.Code, res.Body)
		}
	})
	command := func(member string, revision int64) string {
		return fmt.Sprintf("%s/%s?expectedRevision=%d", owners, membership.MemberRef(org, member), revision)
	}
	getState := func(actor string, revision int64, count int) {
		t.Helper()
		rec := expect(actor, http.MethodGet, owners, "", http.StatusOK)
		var state publicapi.OrganizationOwners
		if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil || state.Revision != revision || len(state.Owners) != count {
			t.Fatalf("unexpected governance state: %s, %v", rec.Body, err)
		}
	}
	expect(second, http.MethodPut, command(reader, 1), "", http.StatusNotFound)
	accountState(second, "disabled")
	expect(first, http.MethodPut, command(second, 1), "", http.StatusBadRequest)
	accountState(second, "active")
	expect(first, http.MethodPut, command(first, 1), "", http.StatusBadRequest)
	getState(first, 1, 1)
	expect(first, http.MethodPut, command(second, 1), "", http.StatusNoContent)
	getState(second, 2, 2)
	if err := invites.Accept(ctx, invitee, "expired-generation", oldCode); err == nil {
		t.Fatal("an old invitation survived a governance revision")
	}
	if err := repos.CreateRepository(ctx, second, strings.Repeat("b", 32), "Second owner", "ORGANIZATION", org, "fixture-"+strings.Repeat("b", 32)); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		actor  string
		target string
		status int
	}
	start := make(chan struct{})
	results := make(chan outcome, 2)
	for _, pair := range [][2]string{{first, second}, {second, first}} {
		go func() {
			<-start
			response := send(pair[0], http.MethodDelete, command(pair[1], 2), "")
			results <- outcome{actor: pair[0], target: pair[1], status: response.Code}
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a.status != http.StatusNoContent {
		a, b = b, a
	}
	if a.status != http.StatusNoContent || b.status != http.StatusNotFound {
		t.Fatalf("competing demotions: %+v %+v", a, b)
	}
	getState(a.actor, 3, 1)
	expect(b.actor, http.MethodGet, base+"/members", "", http.StatusOK)
	expect(b.actor, http.MethodGet, "/api/v1/repositories/"+repo, "", http.StatusNotFound)
	expect(a.actor, http.MethodDelete, base+"/membership", "", http.StatusConflict)
	expect(a.actor, http.MethodPut, command(b.actor, 2), "", http.StatusConflict)
	expect(a.actor, http.MethodPut, command(b.actor, 3), "", http.StatusNoContent)
	expect(b.actor, http.MethodDelete, base+"/membership", "", http.StatusNoContent)
	getState(a.actor, 5, 1)
	newCode, err := invites.Invite(ctx, a.actor, "before-account-freeze", org, handle)
	if err != nil {
		t.Fatal(err)
	}
	if err := repocomposition.SeedTestCollaboration(t, ctx, repos.client, repos.channel, repo, reader, "admin"); err != nil {
		t.Fatal(err)
	}
	accountState(a.actor, "disabled")
	expect(a.actor, http.MethodGet, "/api/v1/repositories/"+repo, "", http.StatusNotFound)
	expect(reader, http.MethodPatch, "/api/v1/repositories/"+repo+"/name",
		`{"name":"Must not be renamed","slug":"frozen-rename","expectedVersion":1}`, http.StatusNotFound)
	expect(a.actor, http.MethodGet, owners, "", http.StatusNotFound)
	expect(a.actor, http.MethodPut, command(reader, 5), "", http.StatusNotFound)
	view := expect(reader, http.MethodGet, "/api/v1/repositories/"+repo, "", http.StatusOK)
	var frozen publicapi.Repository
	if err := json.Unmarshal(view.Body.Bytes(), &frozen); err != nil || frozen.CanManageBinding == nil ||
		*frozen.CanManageBinding || frozen.CanWriteContent == nil || !*frozen.CanWriteContent {
		t.Fatalf("frozen repository exposed governance or lost existing content rights: %s, %v", view.Body, err)
	}
	expect(reader, http.MethodGet, base+"/members", "", http.StatusOK)
	if err := invites.Accept(ctx, invitee, "blocked-after-freeze", newCode); err == nil {
		t.Fatal("a disabled issuer opened membership after the organization froze")
	}
	audit, err := channel.Collection("organizations").Doc(org).Collection("ownerChanges").Documents(ctx).GetAll()
	if err != nil || len(audit) != 4 {
		t.Fatalf("only four successful owner changes should have a governance record: %d %v", len(audit), err)
	}
}
