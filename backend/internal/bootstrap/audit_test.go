package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	entcomposition "github.com/963sup/line-mini-app-bot/internal/business/enterprise/composition"
	identity "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	membership "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	organization "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"github.com/google/uuid"
)

func TestAuditHTTPRechecksOwnerAndEnterpriseAttachment(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-owner-audit")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	owner, outsider, ent := uuid.NewString(), uuid.NewString(), uuid.NewString()
	seedRepositoryTestAccounts(t, db, owner, outsider)
	active := identity.ActiveAccountLookup(db)
	members := newMembershipStore(db, root.ID, active)
	orgs := organization.New(db, root.ID, organization.Dependencies{ActiveAccount: active, OpenOrganization: membership.OpenOrganization, OrganizationMember: members.OrganizationMember, FormalRoster: membership.OrganizationRoster})
	org, err := orgs.Create(ctx, owner, "Test org")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := root.Collection("enterprises").Doc(ent).Set(ctx, map[string]any{"name": "Test enterprise"}); err != nil {
		t.Fatal(err)
	}
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return membership.OpenEnterprise(tx, root, ent, owner)
	}); err != nil {
		t.Fatal(err)
	}
	enterprises := entcomposition.New(db, root.ID, entcomposition.Membership{Role: members.EnterpriseRole, OtherOwner: membership.HasOtherEnterpriseOwner, WriteRole: membership.WriteEnterpriseRole})
	call := func(actor, method, path, body string, code int) *httptest.ResponseRecorder {
		t.Helper()
		mux := http.NewServeMux()
		auth := repositoryTestActor(actor)
		registerAudit(mux, auth, db, root.ID, orgs, members)
		organization.Register(mux, auth, organization.ErrorResponses(), orgs)
		entcomposition.Register(mux, auth, entcomposition.ErrorResponses(), enterprises, entcomposition.ResourceLinks{})
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, code, w.Body)
		}
		return w
	}
	orgURL := "/api/v1/organizations/" + org
	entURL := "/api/v1/enterprises/" + ent
	change := func(role string, expected int) {
		b, _ := json.Marshal(map[string]any{"role": role, "expectedVersion": expected})
		call(owner, "PUT", orgURL+"/base-permission", string(b), 200)
	}
	link := func(attach bool, expected int64) {
		if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			_, err := orgs.EnterpriseAffiliation(tx, root, owner, org, ent, &enterprise.AffiliationChange{Attached: attach, ExpectedRevision: expected})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	events := func(path string) publicapi.AuditPage {
		t.Helper()
		res := call(owner, "GET", path+"/audit-log?action=base_permission_changed", "", 200)
		if res.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(res.Header())
		}
		var page publicapi.AuditPage
		if err := json.NewDecoder(res.Body).Decode(&page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	change("read", 1)
	link(true, 0)
	change("write", 2)
	if page := events(entURL); len(page.Events) != 1 || page.Events[0].Revision == nil || *page.Events[0].Revision != 3 {
		t.Fatal(page)
	}
	if page := events(orgURL); len(page.Events) != 2 {
		t.Fatal(page)
	}
	call(outsider, "GET", orgURL+"/audit-log", "", 404)
	exportURL := entURL + "/audit-exports/" + uuid.NewString()
	rangeBody, _ := json.Marshal(map[string]any{"from": time.Now().UTC().Add(-time.Hour), "until": time.Now().UTC(), "action": "base_permission_changed"})
	call(owner, "PUT", exportURL, string(rangeBody), 503)
	policy := root.Collection("enterprises").Doc(ent).Collection("auditPolicies").Doc("export")
	if _, err := policy.Set(ctx, map[string]any{"revision": 1, "approvedBy": "custodian", "legalBasis": "test", "dataClass": "governance-audit", "exporters": []string{owner}, "downloadSeconds": 60, "retentionSeconds": 120}); err != nil {
		t.Fatal(err)
	}
	call(outsider, "PUT", exportURL, string(rangeBody), 404)
	create := call(owner, "PUT", exportURL, string(rangeBody), 200)
	var receipt publicapi.AuditExport
	if err := json.NewDecoder(create.Body).Decode(&receipt); err != nil || receipt.Count != 1 {
		t.Fatal(receipt, err)
	}
	download := call(owner, "GET", exportURL, "", 200)
	var exported publicapi.AuditPage
	if err := json.NewDecoder(download.Body).Decode(&exported); err != nil || len(exported.Events) != 1 || exported.Events[0].Action != "base_permission_changed" {
		t.Fatal(exported, err)
	}
	call(outsider, "GET", exportURL, "", 404)
	link(false, 1)
	call(owner, "GET", exportURL, "", 404)
	if page := events(entURL); len(page.Events) != 0 {
		t.Fatal(page)
	}
	link(true, 2)
	if page := events(entURL); len(page.Events) != 0 {
		t.Fatal(page)
	}
	change("admin", 3)
	if page := events(entURL); len(page.Events) != 1 || page.Events[0].Revision == nil || *page.Events[0].Revision != 4 {
		t.Fatal(page)
	}
	call(outsider, "PUT", orgURL+"/base-permission", `{"role":"none","expectedVersion":4}`, 404)
	if page := events(orgURL); len(page.Events) != 4 || page.Events[0].Result != "denied" || page.Events[0].Role != nil || page.Events[0].Revision != nil {
		t.Fatal(page)
	}
	status := call(owner, "GET", orgURL+"/base-permission", "", 200)
	var base publicapi.OrganizationBasePermission
	if err := json.NewDecoder(status.Body).Decode(&base); err != nil || base.Version != 4 || base.Role != "admin" {
		t.Fatal(base, err)
	}
	deniedBody, _ := json.Marshal(map[string]any{"userId": outsider, "role": "owner", "expectedVersion": 1, "requestId": "denied-enterprise"})
	for i := 0; i < 2; i++ {
		call(outsider, "PUT", entURL+"/membership", string(deniedBody), 404)
	}
	res := call(owner, "GET", entURL+"/audit-log?requestId=denied-enterprise", "", 200)
	var denied publicapi.AuditPage
	if err := json.NewDecoder(res.Body).Decode(&denied); err != nil || len(denied.Events) != 1 || denied.Events[0].Result != "denied" || denied.Events[0].Role != nil {
		t.Fatal(denied, err)
	}
	// Withdraw ownership after the read, while the response is still held.
	mux := http.NewServeMux()
	session := &deliveryActor{id: owner, beforeDelivery: func() {
		if _, err := db.Collection("users").Doc(owner).Update(ctx, []firestore.Update{{Path: "state", Value: "disabled"}}); err != nil {
			t.Fatal(err)
		}
	}}
	registerAudit(mux, session, db, root.ID, orgs, members)
	pending := httptest.NewRecorder()
	mux.ServeHTTP(pending, httptest.NewRequest("GET", entURL+"/audit-log", nil))
	if pending.Code != 404 || strings.Contains(pending.Body.String(), owner) || strings.Contains(pending.Body.String(), "denied-enterprise") {
		t.Fatal(pending.Code, pending.Body)
	}
	call(owner, "GET", orgURL+"/audit-log", "", 404)
	call(owner, "GET", entURL+"/audit-log", "", 404)
}
