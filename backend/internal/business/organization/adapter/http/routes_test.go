package organizationhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	authorizationhttp "github.com/963sup/line-mini-app-bot/internal/business/authorization/adapter/http"
	authorizationapp "github.com/963sup/line-mini-app-bot/internal/business/authorization/application"

	"cloud.google.com/go/firestore"
	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/adapter/firestore"
	enterprisedb "github.com/963sup/line-mini-app-bot/internal/business/enterprise/adapter/firestore"
	enterprisehttp "github.com/963sup/line-mini-app-bot/internal/business/enterprise/adapter/http"
	sessiondb "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/firestore"
	identityhttp "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/http"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/application/session"
	membershiptest "github.com/963sup/line-mini-app-bot/internal/business/internal/testfixture"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	membershiphttp "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/http"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/application"
	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/domain"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/firestore"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	repoline "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/line"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	teamdb "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/firestore"
	teamhttp "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/http"
	grouphttp "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/http/group"
	teamline "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/line"
	teamdomain "github.com/963sup/line-mini-app-bot/internal/business/team/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/google/uuid"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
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
	store := teamdb.LINEObservation{Store: teamdb.Store{DB: db, Channel: channel}}
	mux := http.NewServeMux()
	resolve := func(_ context.Context, verified string) (string, error) { return verified, nil }
	auth := &identityhttp.Authenticator{ResolveAccount: resolve, Verifier: &owner, ChannelID: channel, LIFFID: "fixture", Sessions: session.New(&sessiondb.SessionStore{Client: db, Issuer: "fixture", Provider: channel}, channel)}
	auth.Register(mux)
	memberships := membershipdb.Store{DB: db, Channel: channel, OrganizationScope: orgdb.MembershipScope, OwnerRevision: orgdb.OwnerRevision, EnterpriseScope: enterprisedb.MembershipScope, TeamParent: teamdb.MembershipParent}
	invitations := &membershipapp.Service{
		Store: memberships,
		Code:  func(_, eventID string) string { return eventID },
	}
	httpapi.RegisterMembership(mux, membershiphttp.Handler{TeamRoster: memberships.TeamRoster, TeamMembers: &membershipapp.TeamMembers{Store: memberships, CanManage: teamdomain.CanManageMember}, Auth: auth, Service: invitations})
	ent := enterprisedb.Store{DB: db, Channel: channel}
	orgs := orgdb.Store{EnterpriseScope: enterprisedb.ResourceScope, OrganizationMember: memberships.OrganizationMember, OpenOrganization: membershipdb.OpenOrganization, ParentIDs: membershipdb.ParentIDs, DB: db, Channel: channel}
	teams := teamdb.Store{OrganizationScope: orgdb.ResourceScope, EnterpriseScope: enterprisedb.ResourceScope, DirectNomination: authorizationdb.DirectNomination, ConsumeBinding: authorizationdb.ConsumeBinding, DB: db, Channel: channel}
	{
		ent.WriteRole, ent.OtherOwner = membershipdb.WriteEnterpriseRole, membershipdb.HasOtherEnterpriseOwner
		ent.Role, ent.ParentIDs, ent.OpenEnterprise = memberships.EnterpriseRole, membershipdb.ParentIDs, membershipdb.OpenEnterprise
		orgs.OrganizationMember, orgs.OpenOrganization, orgs.ParentIDs, orgs.FormalRoster = memberships.OrganizationMember, membershipdb.OpenOrganization, membershipdb.ParentIDs, membershipdb.OrganizationRoster
		teams.OrganizationMember, teams.OrganizationOwner, teams.EnterpriseRole = memberships.OrganizationMember, orgs.FormalOwner, memberships.EnterpriseRole
	}
	orgs.EnterpriseNavigation = ent.NavigationFacts
	ent.Organizations, ent.Teams, ent.AttachOrganization = orgs.EnterpriseOrganizations, teams.EnterpriseTeams, orgs.AttachEnterprise
	governanceErrors := append(ErrorResponses(), enterprisehttp.ErrorResponses()...)
	httpapi.RegisterOrganizations(mux, Handler{ErrorResponses: governanceErrors, Auth: auth, Store: orgs})
	httpapi.RegisterEnterprises(mux, enterprisehttp.Handler{ErrorResponses: governanceErrors, Auth: auth, Store: ent, Governance: ent})
	teams.RequireParentManager = memberships.RequireTeamParentManager
	teams.TeamMember, teams.OpenMembership = memberships.TeamMember, memberships.OpenTeamMembership
	verified := false
	httpapi.RegisterTeams(mux, teamhttp.Handler{ErrorResponses: governanceErrors, Auth: auth, Store: teams, VerifyGroupMember: func(context.Context, string, string) (bool, error) { return verified, nil }})
	grouphttp.Register(mux, teamdb.GroupCatalog{Store: teams, Candidates: membershipdb.TeamCandidates}, auth)
	roomStore := authorizationdb.Store{DB: db, Channel: channel}
	httpapi.RegisterRoomApprovals(mux, authorizationhttp.Handler{Auth: auth, Approvals: &authorizationapp.RoomApprovals{Record: roomStore.Record, IsMember: func(context.Context, string, string) (bool, error) { return verified, nil }}})
	call := func(method, path, body string, code int) []byte {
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
	call("POST", "enterprises", `{"name":"HQ"}`, 403)
	save(root.Collection("enterpriseEntitlements").Doc(firestorekey.Digest([]byte(owner))), map[string]any{"enabled": true})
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
			var detail struct{ CanManage, CanManageTeams bool }
			if err := json.Unmarshal(call("GET", ep, "", 200), &detail); err != nil {
				t.Fatal(err)
			}
			if detail.CanManage || detail.CanManageTeams != (role == "manager") {
				t.Fatalf("role %s: %+v", role, detail)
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
		roleChange := func(target, role, key string, version int, code int) {
			t.Helper()
			body, err := json.Marshal(map[string]any{"userId": target, "role": role, "requestId": key, "expectedVersion": version})
			if err != nil {
				t.Fatal(err)
			}
			call("PUT", ep+"/membership", string(body), code)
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

		owner = ownerID
	}
	original := owner
	owner = actor(other)
	call("GET", ep, "", 404)
	call("POST", ep+"/owners", `{"userId":"`+other+`"}`, 404)
	owner = original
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
	event := webhook.JoinEvent{Source: webhook.GroupSource{GroupId: gid}, Mode: "active", Timestamp: time.Now().UnixMilli(), WebhookEventId: "join"}
	group, ok := linetransport.DecodeGroupEvent(event)
	if !ok {
		t.Fatal("group join was discarded")
	}
	teamObserver := teamline.Observer{Store: store, GroupName: func(context.Context, string) string { return "Team" }}
	repos := &repodb.Store{ConsumeBinding: authorizationdb.ConsumeBinding, Client: db, ChannelID: channel}
	repoObserver := repoline.Observer{Bindings: &repoapp.Bindings{Store: repos}}
	if err := repoObserver.Observe(ctx, event, &group); err != nil {
		t.Fatal(err)
	}
	if err := teamObserver.Observe(ctx, event, &group); err != nil {
		t.Fatal(err)
	}
	mgmt := "teams/" + teamID + "/management"
	payload := `{"groupId":"` + gid + `","managementScope":"enterprise","managementId":"` + enterprise + `","initialMaintainerUserId":"` + string(owner) + `"}`
	call("PUT", mgmt, payload, 404)
	verified = true
	call("PUT", mgmt, payload, 404)
	save(root.Collection("lineGroupSetupOperators").Doc(gid), map[string]any{"userId": string(owner)})
	call("PUT", mgmt, payload, 204)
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
			runTeamBrowser(t, out, mux, teams, store, string(owner), id, gid, auth, repos)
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
	call("PUT", link, "", 204)
	call("PUT", link, "", 204)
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

	list := "organizations/" + id + "/teams"
	if !strings.Contains(string(call("GET", list, "", 200)), teamID) {
		t.Fatal("team missing")
	}
	call("DELETE", link, "", 204)
	if strings.Contains(string(call("GET", list, "", 200)), teamID) {
		t.Fatal("assignment not revoked")
	}
	t.Run("manager can disconnect offline and old receipt cannot undo a later link", func(t *testing.T) {
		path := "teams/" + teamID + "/line-binding"
		unlink := `{"groupId":"` + gid + `","linked":false,"requestId":"` + uuid.NewString() + `"}`
		linkAgain := `{"groupId":"` + gid + `","linked":true,"requestId":"` + uuid.NewString() + `"}`
		owner = viewer
		call("GET", "groups/"+gid+"/team", "", 404)
		call("GET", path, "", 404)
		call("PUT", path, unlink, 404)
		owner = original
		verified = false
		call("PUT", path, unlink, 204)
		call("PUT", path, unlink, 204)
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
		verified = true
		call("PUT", path, link, 204)
		call("PUT", path, link, 204)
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
