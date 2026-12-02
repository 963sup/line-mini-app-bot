package organizationhttp

import (
	"context"
	"encoding/json"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/composition"
	enterprisecomposition "github.com/963sup/line-mini-app-bot/internal/business/enterprise/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	membershiptest "github.com/963sup/line-mini-app-bot/internal/business/internal/testfixture"
	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/adapter/firestore"

	"github.com/963sup/line-mini-app-bot/internal/business/team"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/google/uuid"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type actor string

func (a *actor) Verify(_ context.Context, token string) (authentication.VerifiedIdentity, error) {
	if token != "fixture" {
		return authentication.VerifiedIdentity{}, authentication.ErrRejectedToken
	}
	return authentication.VerifiedIdentity{Subject: string(*a), Name: "Tester", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func TestWorkspaceLifecycle(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires local Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "org-test-local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := db.Close(); e != nil {
			t.Error(e)
		}
	})
	channel := uuid.NewString()
	owner := actor("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	other := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	store := teamcomposition.NewObservations(db, channel)
	mux := http.NewServeMux()
	resolve := func(_ context.Context, verified string) (string, error) { return verified, nil }
	auth := composition.NewAuthenticator(channel, "fixture", &owner)
	auth.BindAccounts(resolve, composition.NewSessions(db, "fixture", channel, channel))
	auth.Register(mux)
	memberships := membershipdb.New(db, channel, membershipdb.ResourceReaders{OrganizationScope: orgdb.MembershipScope, OwnerRevision: orgdb.OwnerRevision, EnterpriseScope: enterprisecomposition.MembershipScope, TeamParent: teamcomposition.MembershipParent})
	invitations := memberships.InvitationsWithCode(func(_, eventID string) string { return eventID })
	membershipdb.RegisterHTTP(mux, auth, memberships, invitations, team.CanManageMember)
	var enterpriseMembership enterprisecomposition.Membership
	orgs := orgdb.Store{EnterpriseScope: enterprisecomposition.ResourceScope, OrganizationMember: memberships.OrganizationMember, OpenOrganization: membershipdb.OpenOrganization, ParentIDs: membershipdb.ParentIDs, DB: db, Channel: channel}
	{
		enterpriseMembership.WriteRole, enterpriseMembership.OtherOwner = membershipdb.WriteEnterpriseRole, membershipdb.HasOtherEnterpriseOwner
		enterpriseMembership.Role, enterpriseMembership.ParentIDs, enterpriseMembership.Open = memberships.EnterpriseRole, membershipdb.ParentIDs, membershipdb.OpenEnterprise
		orgs.OrganizationMember, orgs.OpenOrganization, orgs.ParentIDs, orgs.FormalRoster = memberships.OrganizationMember, membershipdb.OpenOrganization, membershipdb.ParentIDs, membershipdb.OrganizationRoster
	}
	ent := enterprisecomposition.New(db, channel, enterpriseMembership)
	orgs.EnterpriseNavigation = ent.NavigationFacts
	governanceErrors := append(ErrorResponses(), enterprisecomposition.ErrorResponses()...)
	httpapi.RegisterOrganizations(mux, Handler{ErrorResponses: governanceErrors, Auth: auth, Store: orgs})
	teams := teamcomposition.New(db, channel, teamcomposition.Dependencies{
		OrganizationScope: orgdb.ResourceScope, EnterpriseScope: enterprisecomposition.ResourceScope,
		DirectNomination: authorizationdb.DirectNomination, ConsumeBinding: authorizationdb.ConsumeBinding,
		OrganizationMember: memberships.OrganizationMember, OrganizationOwner: orgs.FormalOwner,
		EnterpriseRole: memberships.EnterpriseRole, RequireParentManager: memberships.RequireTeamParentManager,
		TeamMember: memberships.TeamMember, OpenMembership: memberships.OpenTeamMembership,
	})
	enterprisecomposition.Register(mux, auth, governanceErrors, ent, enterprisecomposition.ResourceLinks{Organizations: orgs.EnterpriseOrganizations, Teams: teams.EnterpriseTeams, AttachOrganization: orgs.AttachEnterprise})
	verified := false
	teamcomposition.Register(mux, auth, governanceErrors, teams, func(context.Context, string, string) (bool, error) { return verified, nil })
	teamcomposition.RegisterRooms(mux, auth, teams.Rooms(membershipdb.TeamCandidates))
	authorizationdb.RegisterRoomApprovals(mux, auth, db, channel, func(context.Context, string, string) (bool, error) { return verified, nil })
	callAt := func(t *testing.T, method, path, body string, code int) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer fixture")
		r.Header.Set("Idempotency-Key", "workspace-lifecycle")
		mux.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	call := func(method, path, body string, code int) []byte {
		t.Helper()
		return callAt(t, method, path, body, code)
	}
	var org publicapi.Organization
	if err = json.Unmarshal(call("POST", "organizations", `{"name":"Taipei"}`, 200), &org); err != nil {
		t.Fatal(err)
	}
	root := db.Collection("channels").Doc(channel)
	id := org.OrganizationId
	var provisioned publicapi.EnterpriseLink
	teamID := uuid.NewString()
	gid := "C" + strings.Repeat("a", 32)
	save := func(ref *firestore.DocumentRef, data map[string]any) {
		t.Helper()
		if _, e := ref.Set(ctx, data, firestore.MergeAll); e != nil {
			t.Fatal(e)
		}
	}
	resourceVersions := func(t *testing.T, names ...string) map[string]time.Time {
		t.Helper()
		versions := make(map[string]time.Time)
		for _, name := range names {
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
	t.Run("organization_creation", func(t *testing.T) {
		collections := []string{"organizations", "resourceMembershipStates", "memberships"}
		before := resourceVersions(t, collections...)
		r := httptest.NewRequest(http.MethodPost, "/api/v1/organizations", strings.NewReader(`{"name":"Anonymous"}`))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous owner: %d %s", w.Code, w.Body)
		}
		callAt(t, "POST", "organizations", `{"name":"  "}`, http.StatusBadRequest)
		if !maps.Equal(before, resourceVersions(t, collections...)) {
			t.Fatal("invalid actor or input changed the resource tree")
		}
		savedActor := owner
		defer func() { owner = savedActor }()
		const independent actor = "87654321-4444-4444-8444-876543218765"
		owner = independent
		var created publicapi.Organization
		if err := json.Unmarshal(callAt(t, "POST", "organizations", `{"name":"Independent"}`, http.StatusOK), &created); err != nil || created.OrganizationId == "" || created.OrganizationId == id {
			t.Fatalf("organization creation: %+v (%v)", created, err)
		}
		after := resourceVersions(t, collections...)
		if len(after) != len(before)+3 {
			t.Fatal("organization, owner state and relationship did not commit together")
		}
		for ref, version := range before {
			if !after[ref].Equal(version) {
				t.Fatalf("opening an organization modified another tenant: %s", ref)
			}
		}
		state, err := root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", created.OrganizationId)).Get(ctx)
		if err != nil || state.Data()["ownerUserId"] != string(independent) || state.Data()["membershipOwnerVersion"] != int64(1) {
			t.Fatalf("invalid initial owner state: %v", err)
		}
		foreignView := callAt(t, "GET", "me/organization-context", "", http.StatusOK)
		if strings.Contains(string(foreignView), id) {
			t.Fatal("self-service opening granted access to another organization")
		}
	})
	t.Run("organization_owner_transfer", func(t *testing.T) {
		savedActor := owner
		defer func() { owner = savedActor }()
		const successor actor = "12345678-4444-4444-8444-123456781234"
		var target publicapi.Organization
		if err := json.Unmarshal(callAt(t, "POST", "organizations", `{"name":"Ownership matrix"}`, http.StatusOK), &target); err != nil {
			t.Fatal(err)
		}
		org := root.Collection("organizations").Doc(target.OrganizationId)
		if _, err := membershiptest.SetActive(ctx, org, string(successor), true); err != nil {
			t.Fatal(err)
		}
		endpoint := "organizations/" + org.ID + "/owner"
		request := `{"memberId":"` + membershipdomain.MemberRef(org.ID, string(successor)) + `"}`
		collections := []string{"organizations", "resourceMembershipStates", "memberships", "membershipAudits"}
		before := resourceVersions(t, collections...)
		owner = successor
		callAt(t, "PUT", endpoint, request, http.StatusNotFound)
		owner = savedActor
		foreign := `{"memberId":"` + membershipdomain.MemberRef(id, string(successor)) + `"}`
		callAt(t, "PUT", endpoint, foreign, http.StatusBadRequest)
		if !maps.Equal(before, resourceVersions(t, collections...)) {
			t.Fatal("invalid owner or cross-tenant reference wrote data")
		}
		save(org, map[string]any{"disabled": true})
		before = resourceVersions(t, collections...)
		callAt(t, "PUT", endpoint, request, http.StatusNotFound)
		if !maps.Equal(before, resourceVersions(t, collections...)) {
			t.Fatal("disabled organization accepted a transfer")
		}
		save(org, map[string]any{"disabled": false})
		before = resourceVersions(t, collections...)
		callAt(t, "PUT", endpoint, request, http.StatusNoContent)
		ownerState := root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", org.ID))
		state, err := ownerState.Get(ctx)
		if err != nil || state.Data()["ownerUserId"] != string(successor) || state.Data()["membershipOwnerVersion"] != int64(2) {
			t.Fatalf("invalid transfer state: %v", err)
		}
		stable := resourceVersions(t, collections...)
		for ref, version := range before {
			if ref != ownerState.Path && !stable[ref].Equal(version) {
				t.Fatalf("ownership transfer changed another resource: %s", ref)
			}
		}
		callAt(t, "PUT", endpoint, request, http.StatusNotFound)
		owner = successor
		callAt(t, "PUT", endpoint, request, http.StatusNoContent)
		if !maps.Equal(stable, resourceVersions(t, collections...)) {
			t.Fatal("former owner retry or current owner no-op changed ownership")
		}
	})
	beforeProvisioning := resourceVersions(t, "enterprises", "memberships", "enterpriseEntitlements")
	call("POST", "enterprises", `{"name":"HQ"}`, 403)
	if !maps.Equal(beforeProvisioning, resourceVersions(t, "enterprises", "memberships", "enterpriseEntitlements")) {
		t.Fatal("opening without an entitlement wrote enterprise state")
	}
	entitlement := root.Collection("enterpriseEntitlements").Doc(firestorekey.Digest([]byte(owner)))
	save(entitlement, map[string]any{"enabled": true})
	if !strings.Contains(string(call("GET", "me/organization-context", "", 200)), `"canCreateEnterprise":true`) {
		t.Fatal("eligible user cannot create")
	}
	if err = json.Unmarshal(call("POST", "enterprises", `{"name":"HQ"}`, 200), &provisioned); err != nil {
		t.Fatal(err)
	}
	enterprise := provisioned.Id
	ep := "enterprises/" + enterprise
	call("GET", ep+"/membership", "", 200)
	if !strings.Contains(string(call("POST", "enterprises", `{"name":"HQ"}`, 200)), enterprise) {
		t.Fatal("duplicate enterprise on retry")
	}
	t.Run("enterprise_creation_receipt", func(t *testing.T) {
		firm := root.Collection("enterprises").Doc(enterprise)
		ownerMembership := root.Collection("memberships").Doc(firestorekey.Encode("enterprise", enterprise, string(owner)))
		for _, ref := range []*firestore.DocumentRef{firm, ownerMembership, entitlement} {
			if _, err := ref.Get(ctx); err != nil {
				t.Fatal(err)
			}
		}
		originalActor := owner
		owner = actor(other)
		before := resourceVersions(t, "enterprises", "memberships", "enterpriseEntitlements")
		callAt(t, "POST", "enterprises", `{"name":"HQ"}`, 403)
		if !maps.Equal(before, resourceVersions(t, "enterprises", "memberships", "enterpriseEntitlements")) {
			t.Fatal("another actor changed the enterprise or provisioning state")
		}
		owner = originalActor
		save(entitlement, map[string]any{"enabled": false})
		before = resourceVersions(t, "enterprises", "memberships", "enterpriseEntitlements")
		callAt(t, "POST", "enterprises", `{"name":"HQ"}`, 403)
		if !maps.Equal(before, resourceVersions(t, "enterprises", "memberships", "enterpriseEntitlements")) {
			t.Fatal("withdrawn entitlement allowed a retry to change data")
		}
		save(entitlement, map[string]any{"enabled": true})
	})
	if !strings.Contains(string(call("GET", "me/organization-context", "", 200)), enterprise) {
		t.Fatal("empty enterprise not discoverable")
	}
	{
		stranger := actor("dddddddd-dddd-4ddd-8ddd-dddddddddddd")
		ownerID := owner
		ref := root.Collection("memberships").Doc(firestorekey.Encode("enterprise", enterprise, string(stranger)))
		owner = stranger
		for _, role := range []string{"member", "manager"} {
			save(ref, map[string]any{"resourceType": "enterprise", "resourceId": enterprise, "userId": string(stranger), "role": role, "generation": 1, "version": 1, "status": "active"})
			before := resourceVersions(t, "enterprises", "organizations", "teams", "memberships")
			var detail struct{ CanManage, CanManageTeams bool }
			if err := json.Unmarshal(call("GET", ep, "", 200), &detail); err != nil {
				t.Fatal(err)
			}
			if detail.CanManage || detail.CanManageTeams != (role == "manager") {
				t.Fatalf("role %s: %+v", role, detail)
			}
			if !maps.Equal(before, resourceVersions(t, "enterprises", "organizations", "teams", "memberships")) {
				t.Fatal("enterprise detail updated a governance resource")
			}
			call("GET", ep+"/membership", "", 404)
			call("POST", ep+"/owners", `{"userId":"`+other+`"}`, 404)
		}
		save(root.Collection("enterprises").Doc(enterprise), map[string]any{"disabled": true})
		call("GET", ep, "", 404)
		save(root.Collection("enterprises").Doc(enterprise), map[string]any{"disabled": false, "managerUserIds": []string{string(stranger)}})
		save(ref, map[string]any{"status": "removed", "version": 2})
		call("GET", ep+"/membership", "", 404)
		call("GET", ep, "", 404)
		if strings.Contains(string(call("GET", "me/organization-context", "", 200)), enterprise) {
			t.Fatal("revoked manager appears in navigation")
		}
		owner = ownerID
		roleChangeAt := func(t *testing.T, path, target, role, key string, version int, code int) {
			t.Helper()
			body, err := json.Marshal(map[string]any{"userId": target, "role": role, "requestId": key, "expectedVersion": version})
			if err != nil {
				t.Fatal(err)
			}
			callAt(t, "PUT", path, string(body), code)
		}
		roleChange := func(target, role, key string, version, code int) {
			t.Helper()
			roleChangeAt(t, ep+"/membership", target, role, key, version, code)
		}
		roleChange(string(owner), "removed", "last-owner", 0, 409)
		roleChange(string(stranger), "manager", "manager", 0, 204)
		roleChange(string(stranger), "manager", "manager", 0, 204)
		roleChange(string(stranger), "member", "stale", 0, 409)
		owner = stranger
		roleChange(other, "owner", "denied", 1, 404)
		owner = ownerID
		roleChange(string(stranger), "removed", "remove", 1, 204)
		roleChange(string(stranger), "owner", "promote", 2, 204)
		roleChange(string(stranger), "member", "demote", 3, 204)
		roleChange(string(stranger), "owner", "promote", 2, 204)

		matrixID := uuid.NewString()
		matrixPath := "enterprises/" + matrixID + "/membership"
		enterpriseRef := root.Collection("enterprises").Doc(matrixID)
		save(enterpriseRef, map[string]any{"name": "Membership matrix"})
		memberRef := root.Collection("memberships").Doc(firestorekey.Encode("enterprise", matrixID, string(stranger)))
		save(memberRef, map[string]any{"resourceType": "enterprise", "resourceId": matrixID, "userId": string(stranger), "role": "member", "generation": 1, "version": 1, "status": "active"})
		foreignEnterprise := uuid.NewString()
		save(root.Collection("enterprises").Doc(foreignEnterprise), map[string]any{"name": "Unrelated enterprise"})
		if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			if err := membershipdb.OpenEnterprise(tx, root, foreignEnterprise, other); err != nil {
				return err
			}
			return membershipdb.OpenEnterprise(tx, root, matrixID, string(ownerID))
		}); err != nil {
			t.Fatal(err)
		}
		snapshot := func(t *testing.T, ref *firestore.DocumentRef) *firestore.DocumentSnapshot {
			t.Helper()
			value, err := ref.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			return value
		}
		readVersion := func(t *testing.T, want int) {
			t.Helper()
			var fields map[string]int
			if err := json.Unmarshal(callAt(t, "GET", matrixPath, "", 200), &fields); err != nil {
				t.Fatal(err)
			}
			version, exists := fields["version"]
			if len(fields) != 1 || !exists || version != want {
				t.Fatalf("expected only version %d, got %v", want, fields)
			}
		}
		for index, role := range []string{"manager", "owner", "member", "removed"} {
			t.Run("enterprise_membership_"+role, func(t *testing.T) {
				version := index
				key := "matrix-" + role
				target := string(stranger)
				assertDenied := func() {
					t.Helper()
					before := snapshot(t, enterpriseRef).UpdateTime
					memberBefore := snapshot(t, memberRef).UpdateTime
					if body := callAt(t, "GET", matrixPath, "", 404); strings.Contains(string(body), `"version"`) {
						t.Fatalf("denial disclosed membership version: %s", body)
					}
					roleChangeAt(t, matrixPath, target, role, key, version, 404)
					receipt := root.Collection("membershipAudits").Doc(firestorekey.Encode("enterprise_role", matrixID, string(owner), key))
					if _, err := receipt.Get(ctx); status.Code(err) != codes.NotFound {
						t.Fatalf("denial created an audit receipt: %v", err)
					}
					if !before.Equal(snapshot(t, enterpriseRef).UpdateTime) || !memberBefore.Equal(snapshot(t, memberRef).UpdateTime) {
						t.Fatal("denial changed the enterprise or membership")
					}
				}
				owner = actor(other)
				assertDenied()
				owner = ownerID
				save(enterpriseRef, map[string]any{"disabled": true})
				assertDenied()
				save(enterpriseRef, map[string]any{"disabled": false})
				readVersion(t, version)
				roleChangeAt(t, matrixPath, target, role, key, version, 204)
				member := snapshot(t, memberRef).Data()
				if role == "removed" && member["status"] != "removed" || role != "removed" && (member["status"] != "active" || member["role"] != role) {
					t.Fatalf("wrong membership after %s: %v", role, member)
				}
				memberBeforeReplay := snapshot(t, memberRef).UpdateTime
				roleChangeAt(t, matrixPath, target, role, key, version, 204)
				if !memberBeforeReplay.Equal(snapshot(t, memberRef).UpdateTime) {
					t.Fatal("replay changed the membership")
				}
				readVersion(t, version+1)
				if role != "owner" {
					owner = stranger
					assertDenied()
					owner = ownerID
				}
			})
		}

		owner = ownerID
	}
	original := owner
	owner = actor(other)
	call("GET", ep, "", 404)
	call("POST", ep+"/owners", `{"userId":"`+other+`"}`, 404)
	owner = original
	t.Run("attach_organization_requires_both_owners", func(t *testing.T) {
		foreign := root.Collection("organizations").Doc(uuid.NewString())
		if _, err := membershiptest.Organization(ctx, foreign, other); err != nil {
			t.Fatal(err)
		}
		before := resourceVersions(t, "enterprises", "organizations", "memberships")
		callAt(t, "POST", ep+"/organizations", `{"organizationId":"`+foreign.ID+`"}`, http.StatusNotFound)
		owner = actor(other)
		callAt(t, "POST", ep+"/organizations", `{"organizationId":"`+foreign.ID+`"}`, http.StatusNotFound)
		owner = original
		if !maps.Equal(before, resourceVersions(t, "enterprises", "organizations", "memberships")) {
			t.Fatal("a single-sided owner changed either resource")
		}
		firm := root.Collection("enterprises").Doc(enterprise)
		save(firm, map[string]any{"disabled": true})
		before = resourceVersions(t, "enterprises", "organizations", "memberships")
		callAt(t, "POST", ep+"/organizations", `{"organizationId":"`+id+`"}`, http.StatusNotFound)
		if !maps.Equal(before, resourceVersions(t, "enterprises", "organizations", "memberships")) {
			t.Fatal("disabled enterprise allowed the organization link")
		}
		save(firm, map[string]any{"disabled": false})
	})
	call("POST", ep+"/organizations", `{"organizationId":"`+id+`"}`, 200)
	{
		entRef := root.Collection("enterprises").Doc(enterprise)
		save(entRef, map[string]any{"disabled": true})
		ctxView := string(call("GET", "me/organization-context", "", 200))
		if strings.Contains(ctxView, enterprise) || strings.Contains(ctxView, "HQ") || !strings.Contains(ctxView, id) {
			t.Fatalf("disabled enterprise or missing organization in navigation: %s", ctxView)
		}
		save(entRef, map[string]any{"disabled": false})
	}
	linked := root.Collection("organizations").Doc(id)
	before, err := linked.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	call("POST", ep+"/organizations", `{"organizationId":"`+id+`"}`, 200)
	after, err := linked.Get(ctx)
	if err != nil || !before.UpdateTime.Equal(after.UpdateTime) {
		t.Fatalf("replayed attachment changed the organization: %v", err)
	}
	code, err := invitations.Invite(ctx, string(owner), "join-organization", id)
	if err != nil {
		t.Fatal(err)
	}
	if err := invitations.Accept(ctx, other, "accept-organization", code); err != nil {
		t.Fatal(err)
	}
	owner = actor(other)
	if !strings.Contains(string(call("GET", ep, "", 200)), `"canManage":false`) {
		t.Fatal("member acquired owner privileges")
	}
	owner = original
	call("PUT", ep+"/membership", `{"userId":"`+other+`","role":"owner","requestId":"other-owner","expectedVersion":4}`, 204)
	owner = actor(other)
	if !strings.Contains(string(call("GET", ep, "", 200)), `"canManage":true`) {
		t.Fatal("additional owner cannot manage")
	}
	owner = original
	selection := `{"organizationId":"` + id + `"}`
	call("PUT", "me/organization-context", selection, 200)
	call("PUT", "me/organization-context", `{"organizationId":"`+uuid.NewString()+`"}`, 404)
	if !strings.Contains(string(call("GET", "me/organization-context", "", 200)), `"groupLabel":"HQ"`) {
		t.Fatal("missing selected enterprise")
	}
	t.Run("organization_context_preference_follows_current_membership", func(t *testing.T) {
		originalActor := owner
		defer func() { owner = originalActor }()
		const guest actor = "11111111-1111-4111-8111-111111111111"
		var target publicapi.Organization
		if err := json.Unmarshal(callAt(t, "POST", "organizations", `{"name":"Context matrix"}`, 200), &target); err != nil {
			t.Fatal(err)
		}
		owner = guest
		var owned publicapi.Organization
		if err := json.Unmarshal(callAt(t, "POST", "organizations", `{"name":"Other tenant"}`, 200), &owned); err != nil {
			t.Fatal(err)
		}
		const path = "me/organization-context"
		selectOrg := func(id string, status int) []byte {
			t.Helper()
			return callAt(t, "PUT", path, `{"organizationId":"`+id+`"}`, status)
		}
		pref := root.Collection("organizationPreferences").Doc(firestorekey.Digest([]byte(guest)))
		stored := func(want string) time.Time {
			t.Helper()
			snapshot, err := pref.Get(ctx)
			if err != nil || snapshot.Data()["organizationId"] != want {
				t.Fatalf("expected stored preference %s: %v", want, err)
			}
			return snapshot.UpdateTime
		}
		checkHidden := func() {
			t.Helper()
			if body := callAt(t, "GET", path, "", 200); strings.Contains(string(body), target.OrganizationId) {
				t.Fatalf("context exposed inaccessible organization: %s", body)
			}
		}
		selectOrg(owned.OrganizationId, 200)
		before := stored(owned.OrganizationId)
		selectOrg(target.OrganizationId, 404)
		checkHidden()
		if !before.Equal(stored(owned.OrganizationId)) {
			t.Fatal("foreign selection or query changed preference")
		}
		owner = originalActor
		invitation, err := invitations.Invite(ctx, string(owner), "context-join", target.OrganizationId)
		if err != nil {
			t.Fatal(err)
		}
		if err := invitations.Accept(ctx, string(guest), "context-accept", invitation); err != nil {
			t.Fatal(err)
		}
		owner = guest
		if body := selectOrg(target.OrganizationId, 200); !strings.Contains(string(body), target.OrganizationId) {
			t.Fatalf("authorized selection did not include target: %s", body)
		}
		selectedAt := stored(target.OrganizationId)
		organizationRef := root.Collection("organizations").Doc(target.OrganizationId)
		save(organizationRef, map[string]any{"disabled": true})
		selectOrg(target.OrganizationId, 404)
		checkHidden()
		save(organizationRef, map[string]any{"disabled": false})
		owner = originalActor
		callAt(t, "DELETE", "organizations/"+target.OrganizationId+"/members/"+membershipdomain.MemberRef(target.OrganizationId, string(guest)), "", 204)
		owner = guest
		selectOrg(target.OrganizationId, 404)
		checkHidden()
		if !selectedAt.Equal(stored(target.OrganizationId)) {
			t.Fatal("revocation, lifecycle change or denied selection rewrote stored preference")
		}
	})

	event := webhook.JoinEvent{Source: webhook.GroupSource{GroupId: gid}, Mode: "active", Timestamp: time.Now().UnixMilli(), WebhookEventId: "join"}
	group, ok := linetransport.DecodeGroupEvent(event)
	if !ok {
		t.Fatal("group join was discarded")
	}
	teamObserver := store.LINEObserver(func(context.Context, string) string { return "Team" })
	repos := repocomposition.New(db, channel, repocomposition.Dependencies{ConsumeBinding: authorizationdb.ConsumeBinding, VerifyGroupMember: chatMember(gid).IsMember})
	repoObserver := repos.LINEObserver()
	if err := repoObserver.Observe(ctx, event, &group); err != nil {
		t.Fatal(err)
	}
	if err := teamObserver.Observe(ctx, event, &group); err != nil {
		t.Fatal(err)
	}
	mgmt := "teams/" + teamID + "/management"
	payload := `{"groupId":"` + gid + `","managementScope":"enterprise","managementId":"` + enterprise + `","initialMaintainerUserId":"` + string(owner) + `"}`
	teamDoc := root.Collection("teams").Doc(teamID)
	teamRoom := root.Collection("teamLineGroups").Doc(gid)
	maintainerState := root.Collection("memberships").Doc(firestorekey.Encode("team", teamID, string(owner)))
	assertUnopened := func(t *testing.T) {
		t.Helper()
		for _, ref := range []*firestore.DocumentRef{teamDoc, maintainerState, root.Collection("membershipAudits").Doc(firestorekey.Encode("team_opened", teamID)), teamDoc.Collection("lineBindingChanges").Doc("activation")} {
			if _, err := ref.Get(ctx); status.Code(err) != codes.NotFound {
				t.Fatalf("denied activation wrote %s: %v", ref.Path, err)
			}
		}
	}
	call("PUT", mgmt, payload, 404)
	verified = true
	call("PUT", mgmt, payload, 404)
	assertUnopened(t)
	save(root.Collection("lineGroupSetupOperators").Doc(gid), map[string]any{"userId": string(owner)})
	t.Run("initial_maintainer_requires_parent_membership", func(t *testing.T) {
		before := resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")
		foreign := strings.Replace(payload, `"initialMaintainerUserId":"`+string(owner)+`"`, `"initialMaintainerUserId":"98765432-4444-4444-8444-123456789012"`, 1)
		callAt(t, "PUT", mgmt, foreign, http.StatusNotFound)
		assertUnopened(t)
		if !maps.Equal(before, resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")) {
			t.Fatal("unqualified maintainer modified governance records")
		}
	})
	call("PUT", mgmt, payload, 204)
	t.Run("enable_team_and_save_qualified_maintainer", func(t *testing.T) {
		checks := []struct {
			ref    *firestore.DocumentRef
			fields map[string]any
		}{
			{teamDoc, map[string]any{"managementScope": "enterprise", "managementId": enterprise, "status": "ACTIVE", "initialMaintainerUserId": string(owner)}},
			{teamRoom, map[string]any{"teamId": teamID}},
			{maintainerState, map[string]any{"role": "maintainer", "status": "active", "version": int64(1)}},
		}
		for _, check := range checks {
			doc, err := check.ref.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for key, value := range check.fields {
				if doc.Data()[key] != value {
					t.Fatalf("wrong value for %s/%s: %v", check.ref.Path, key, doc.Data())
				}
			}
		}
		stable := resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")
		callAt(t, "PUT", mgmt, payload, http.StatusNoContent)
		if !maps.Equal(stable, resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")) {
			t.Fatal("activation retry rewrote the Team or its initial qualification")
		}
	})
	if err = teamObserver.Observe(ctx, event, &group); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(call("GET", "groups/"+gid+"/team", "", 200)), teamID) {
		t.Fatal("group did not resolve its independent team")
	}
	verified = false
	call("GET", "groups/"+gid+"/team", "", 404)
	verified = true
	if out := os.Getenv("MINIAPP_BROWSER_EXPORT"); out != "" {
		t.Run("browser team opening and attendance selection", func(t *testing.T) {
			save(db.Collection("users").Doc(string(owner)), map[string]any{"state": "active"})
			save(db.Collection("externalIdentities").Doc(firestorekey.Encode("fixture", channel, string(owner))),
				map[string]any{"userId": string(owner), "issuer": "fixture", "provider": channel, "subject": string(owner)})
			runTeamBrowser(t, out, mux, db, channel, store, string(owner), id, gid, auth, repos)
		})
	}
	link := "organizations/" + id + "/enterprise-teams/" + teamID
	foreignID := uuid.NewString()
	foreign := root.Collection("organizations").Doc(foreignID)
	if _, err := membershiptest.Organization(ctx, foreign, string(owner)); err != nil {
		t.Fatal(err)
	}
	if _, err := foreign.Update(ctx, []firestore.Update{{Path: "enterpriseId", Value: uuid.NewString()}}); err != nil {
		t.Fatal(err)
	}
	call("PUT", "organizations/"+foreignID+"/enterprise-teams/"+teamID, "", 404)
	call("PUT", mgmt, `{"groupId":"`+gid+`","managementScope":"organization","managementId":"`+id+`","initialMaintainerUserId":"`+string(owner)+`"}`, 409)
	assignment := root.Collection("organizations").Doc(id).Collection("enterpriseTeams").Doc(teamID)
	const outsider actor = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	t.Run("assign_enterprise_team", func(t *testing.T) {
		before := resourceVersions(t, "organizations", "teams", "memberships", "membershipAudits")
		owner = outsider
		callAt(t, "PUT", link, "", http.StatusNotFound)
		owner = original
		if _, err := assignment.Get(ctx); status.Code(err) != codes.NotFound {
			t.Fatalf("denied assignment left a link: %v", err)
		}
		callAt(t, "PUT", link, "", http.StatusNoContent)
		callAt(t, "PUT", link, "", http.StatusNoContent)
		rows, err := assignment.Parent.Documents(ctx).GetAll()
		if err != nil || len(rows) != 1 || rows[0].Ref.ID != teamID || rows[0].Data()["teamId"] != teamID {
			t.Fatalf("assignment or replay persisted an incorrect link: %v (%v)", rows, err)
		}
		if !maps.Equal(before, resourceVersions(t, "organizations", "teams", "memberships", "membershipAudits")) {
			t.Fatal("assigning a team rewrote the organization, team or qualifications")
		}
	})
	viewer := actor("cccccccc-cccc-4ccc-8ccc-cccccccccccc")
	{
		code, err := invitations.Invite(ctx, string(owner), "viewer", id)
		if err != nil {
			t.Fatal(err)
		}
		if err := invitations.Accept(ctx, string(viewer), "viewer-accepted", code); err != nil {
			t.Fatal(err)
		}
	}
	owner = viewer
	if strings.Contains(string(call("GET", ep, "", 200)), teamID) {
		t.Fatal("unqualified viewer saw team")
	}
	owner = original
	// Exercise the existing internal Team grant and revoke on the same room as the browser.
	call("PUT", ep+"/membership", `{"userId":"`+string(viewer)+`","role":"member","requestId":"viewer-member","expectedVersion":5}`, 204)
	memberPath := "teams/" + teamID + "/members/" + string(viewer)
	grant := `{"role":"member","expectedVersion":0,"requestId":"` + uuid.NewString() + `"}`
	call("PUT", memberPath, grant, 204)
	call("PUT", memberPath, grant, 204)
	if !strings.Contains(string(call("GET", "teams/"+teamID+"/members", "", 200)), string(viewer)) {
		t.Fatal("missing granted member")
	}
	owner = viewer
	if roster := string(call("GET", "teams/"+teamID+"/members", "", 200)); strings.Contains(roster, string(original)) || !strings.Contains(roster, `"canManageMembers":false`) {
		t.Fatal("read-only roster exposed management or user identity")
	}
	call("PUT", memberPath, grant, 404)
	call("GET", "groups/"+gid, "", 200)
	call("GET", "groups/"+gid+"/team", "", 200)
	call("GET", "teams/"+teamID+"/line-binding", "", 404)
	owner = original
	call("PUT", memberPath, `{"role":"removed","expectedVersion":0,"requestId":"`+uuid.NewString()+`"}`, 409)
	call("PUT", memberPath, `{"role":"removed","expectedVersion":1,"requestId":"`+uuid.NewString()+`"}`, 204)
	owner = viewer
	call("GET", "groups/"+gid, "", 404)
	call("GET", "groups/"+gid+"/team", "", 404)
	owner = original

	t.Run("room_team_and_manager_binding_follow_current_authority", func(t *testing.T) {
		defer func() { owner = original }()
		teamRef := root.Collection("teams").Doc(teamID)
		roomRef := root.Collection("teamLineGroups").Doc(gid)
		targets := []*firestore.DocumentRef{teamRef, roomRef}
		paths := []string{"groups/" + gid + "/team", "teams/" + teamID + "/line-binding"}
		for _, tc := range []struct {
			name    string
			actor   actor
			allowed bool
		}{
			{"manager", original, true},
			{"foreign_organization_owner", "11111111-1111-4111-8111-111111111111", false},
			{"revoked_member", viewer, false},
			{"disabled", original, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				owner = tc.actor
				if tc.name == "disabled" {
					if _, err := teamRef.Update(ctx, []firestore.Update{{Path: "disabled", Value: true}}); err != nil {
						t.Fatal(err)
					}
					defer func() {
						if _, err := teamRef.Update(ctx, []firestore.Update{{Path: "disabled", Value: false}}); err != nil {
							t.Error(err)
						}
					}()
				}
				versions := make([]time.Time, len(targets))
				for i, ref := range targets {
					doc, err := ref.Get(ctx)
					if err != nil {
						t.Fatal(err)
					}
					versions[i] = doc.UpdateTime
				}
				wantStatus := 404
				if tc.allowed {
					wantStatus = 200
				}
				for i, path := range paths {
					body := callAt(t, "GET", path, "", wantStatus)
					if strings.Contains(string(body), []string{teamID, gid}[i]) != tc.allowed {
						t.Fatalf("%s: incorrect visibility: %s", path, body)
					}
				}
				for i, ref := range targets {
					doc, err := ref.Get(ctx)
					if err != nil || !versions[i].Equal(doc.UpdateTime) {
						t.Fatalf("read rewrote %s: %v", ref.Path, err)
					}
				}
			})
		}
	})

	list := "organizations/" + id + "/teams"
	t.Run("organization_team_list", func(t *testing.T) {
		before := resourceVersions(t, "organizations", "teams", "memberships", "membershipAudits")
		if body := callAt(t, "GET", list, "", http.StatusOK); !strings.Contains(string(body), teamID) {
			t.Fatalf("manager cannot see the assigned team: %s", body)
		}
		owner = viewer
		if body := callAt(t, "GET", list, "", http.StatusOK); strings.Contains(string(body), teamID) {
			t.Fatalf("revoked team member still sees the team: %s", body)
		}
		owner = outsider
		callAt(t, "GET", list, "", http.StatusNotFound)
		owner = original
		if !maps.Equal(before, resourceVersions(t, "organizations", "teams", "memberships", "membershipAudits")) {
			t.Fatal("listing teams changed governance data")
		}
	})
	t.Run("remove_enterprise_team", func(t *testing.T) {
		before, err := assignment.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		owner = viewer
		callAt(t, "DELETE", link, "", http.StatusNotFound)
		owner = original
		save(teamDoc, map[string]any{"disabled": true})
		callAt(t, "DELETE", link, "", http.StatusNotFound)
		save(teamDoc, map[string]any{"disabled": false})
		after, err := assignment.Get(ctx)
		if err != nil || !before.UpdateTime.Equal(after.UpdateTime) {
			t.Fatalf("denied removal changed the link: %v", err)
		}
		resources := resourceVersions(t, "organizations", "teams", "memberships", "membershipAudits")
		callAt(t, "DELETE", link, "", http.StatusNoContent)
		callAt(t, "DELETE", link, "", http.StatusNoContent)
		if _, err := assignment.Get(ctx); status.Code(err) != codes.NotFound {
			t.Fatalf("assignment not removed: %v", err)
		}
		if body := callAt(t, "GET", list, "", http.StatusOK); strings.Contains(string(body), teamID) || !maps.Equal(resources, resourceVersions(t, "organizations", "teams", "memberships", "membershipAudits")) {
			t.Fatalf("removal changed governance resource or still appears in roster: %s", body)
		}
	})
	t.Run("manager can disconnect offline and old receipt cannot undo a later link", func(t *testing.T) {
		path := "teams/" + teamID + "/line-binding"
		unlink := `{"groupId":"` + gid + `","linked":false,"requestId":"` + uuid.NewString() + `"}`
		linkAgain := `{"groupId":"` + gid + `","linked":true,"requestId":"` + uuid.NewString() + `"}`
		owner = viewer
		before := resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")
		call("GET", "groups/"+gid+"/team", "", 404)
		call("GET", path, "", 404)
		call("PUT", path, unlink, 404)
		if !maps.Equal(before, resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")) {
			t.Fatal("denied unlink changed Team or room data")
		}
		owner = original
		verified = false
		call("PUT", path, unlink, 204)
		unlinked := resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")
		call("PUT", path, unlink, 204)
		if !maps.Equal(unlinked, resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")) {
			t.Fatal("replayed unlink changed Team or room data")
		}
		call("PUT", path, linkAgain, 404)
		save(root.Collection("lineGroupSetupOperators").Doc(gid), map[string]any{"userId": string(owner)})
		call("PUT", path, linkAgain, 404)
		verified = true
		call("PUT", path, linkAgain, 204)
		call("PUT", path, unlink, 204)
		doc, err := root.Collection("teams").Doc(teamID).Get(ctx)
		if err != nil || doc.Data()["groupId"] != gid {
			t.Fatalf("replayed unlink changed new binding: %v %v", doc, err)
		}
	})

	t.Run("room operator approves and a different manager links the team", func(t *testing.T) {
		path := "teams/" + teamID + "/line-binding"
		call("PUT", path, `{"groupId":"`+gid+`","linked":false,"requestId":"`+uuid.NewString()+`"}`, 204)
		id := uuid.NewString()
		proposal := "groups/" + gid + "/binding-requests/" + id
		body := `"kind":"team","target":"` + teamID + `"}`
		link := `{"groupId":"` + gid + `","linked":true,"requestId":"` + id + `"}`
		save(root.Collection("lineGroupSetupOperators").Doc(gid), map[string]any{"userId": string(viewer)})
		before := resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")
		owner = actor(other)
		verified = false
		call("PUT", proposal, `{"action":"request",`+body, 404)
		verified = true
		call("PUT", proposal, `{"action":"request",`+body, 204)
		call("PUT", proposal, `{"action":"approve",`+body, 404)
		owner = original
		call("PUT", path, link, 404)
		owner = viewer
		call("PUT", proposal, `{"action":"approve",`+body, 204)
		call("PUT", path, link, 404)
		owner = original
		verified = false
		call("PUT", path, link, 404)
		if !maps.Equal(before, resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")) {
			t.Fatal("incomplete consent or revoked manager wrote a room binding")
		}
		if _, err := teamDoc.Collection("lineBindingChanges").Doc(id).Get(ctx); status.Code(err) != codes.NotFound {
			t.Fatalf("denied bind issued a receipt: %v", err)
		}
		verified = true
		call("PUT", path, link, 204)
		stable := resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")
		call("PUT", path, link, 204)
		if !maps.Equal(stable, resourceVersions(t, "teams", "teamLineGroups", "memberships", "membershipAudits")) {
			t.Fatal("binding replay rewrote Team or room data")
		}
	})
	transfer := "organizations/" + id + "/owner"
	memberTarget := `{"memberId":"` + membershipdomain.MemberRef(id, other) + `"}`
	call("PUT", transfer, `{"memberId":"`+membershipdomain.MemberRef(id, string(original))+`"}`, 204)
	call("PUT", transfer, `{"memberId":"`+membershipdomain.MemberRef(foreignID, other)+`"}`, 400)
	call("PUT", transfer, memberTarget, 204)
	call("PUT", transfer, memberTarget, 404)
	orgPath := "organizations/" + id
	if !strings.Contains(string(call("GET", orgPath+"/members", "", 200)), `"canLeave":true`) {
		t.Fatal("previous owner cannot leave as a member")
	}
	call("DELETE", orgPath+"/membership", "", 204)
	call("GET", orgPath+"/members", "", 404)
	owner = actor(other)
	if !strings.Contains(string(call("GET", orgPath+"/members", "", 200)), `"canRemove":true`) {
		t.Fatal("successor does not have owner capabilities")
	}
}
