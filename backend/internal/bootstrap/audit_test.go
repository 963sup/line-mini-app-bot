package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	"io"
	"maps"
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
	t.Run("lifecycle projection is owner scoped and read only", func(t *testing.T) {
		repo := root.Collection("repositories").NewDoc()
		receipt := repo.Collection("changes").Doc("4")
		if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			if err := tx.Set(repo, map[string]any{"ownerId": org, "ownerType": "ORGANIZATION"}); err != nil {
				return err
			}
			return tx.Set(receipt, map[string]any{"action": "deleted", "repositoryId": repo.ID, "actorUserId": owner, "ownerId": org, "ownerType": "ORGANIZATION", "previousStatus": "ACTIVE", "status": "DELETED", "version": 4, "at": firestore.ServerTimestamp})
		}); err != nil {
			t.Fatal(err)
		}
		personal := root.Collection("repositories").NewDoc()
		if _, err := personal.Set(ctx, map[string]any{"ownerId": org, "ownerType": "USER"}); err != nil {
			t.Fatal(err)
		}
		if _, err := personal.Collection("changes").Doc("4").Set(ctx, map[string]any{
			"action": "deleted", "repositoryId": personal.ID, "actorUserId": owner,
			"ownerId": org, "ownerType": "ORGANIZATION", "previousStatus": "ACTIVE",
			"status": "DELETED", "version": 4, "at": firestore.ServerTimestamp,
		}); err != nil {
			t.Fatal(err)
		}
		checkRepositoryReceipts := func(want int) {
			t.Helper()
			response := call(owner, "GET", orgURL+"/audit-log?action=deleted", "", 200)
			var page publicapi.AuditPage
			if err := json.NewDecoder(response.Body).Decode(&page); err != nil || len(page.Events) != want {
				t.Fatalf("repository audit receipts: %+v, want %d (%v)", page, want, err)
			}
		}
		checkRepositoryReceipts(1)
		if _, err := repo.Update(ctx, []firestore.Update{{Path: "ownerId", Value: "another-owner"}}); err != nil {
			t.Fatal(err)
		}
		checkRepositoryReceipts(0)
		if _, err := repo.Update(ctx, []firestore.Update{{Path: "ownerId", Value: org}}); err != nil {
			t.Fatal(err)
		}
		subject := "U" + strings.ReplaceAll(uuid.NewString(), "-", "")
		accounts := identity.NewLINEAccounts(db, "123")
		disabledID, err := accounts.Resolve(ctx, subject)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Collection("users").Doc(disabledID).Update(ctx, []firestore.Update{{Path: "state", Value: "disabled"}}); err != nil {
			t.Fatal(err)
		}
		auth := identity.NewAuthenticator("11", "fixture", &lineplatform.Verifier{ChannelID: "11", Client: &http.Client{Transport: miniAppRoundTrip(func(*http.Request) (*http.Response, error) {
			body := fmt.Sprintf(`{"iss":"https://access.line.me","aud":"11","sub":%q,"exp":%d}`, subject, time.Now().Add(time.Hour).Unix())
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}})
		auth.BindAccounts(accounts.Resolve, nil)
		initial := http.NewServeMux()
		registerAudit(initial, auth, db, root.ID, orgs, members)
		for _, scope := range []struct {
			name, url string
			ref       *firestore.DocumentRef
		}{{"Organization", orgURL, root.Collection("organizations").Doc(org)}, {"Enterprise", entURL, root.Collection("enterprises").Doc(ent)}} {
			policy := scope.ref.Collection("auditPolicies").Doc("export")
			if _, err := policy.Set(ctx, map[string]any{"revision": 1, "approvedBy": "custodian", "legalBasis": "test", "dataClass": "governance-audit", "exporters": []string{owner}, "downloadSeconds": 60, "retentionSeconds": 120}); err != nil {
				t.Fatal(err)
			}
			id := uuid.NewString()
			exported := scope.url + "/audit-exports/" + id
			body, _ := json.Marshal(map[string]any{"from": time.Now().UTC().Add(-time.Hour), "until": time.Now().UTC(), "action": "deleted"})
			call(owner, "PUT", exported, string(body), 200)
			snapshot := func() map[string]time.Time {
				t.Helper()
				state := map[string]time.Time{}
				for _, collection := range []*firestore.CollectionRef{repo.Collection("changes"), scope.ref.Collection("auditExports"), scope.ref.Collection("auditExportDeletions"), scope.ref.Collection("governanceDenials")} {
					rows, err := collection.Documents(ctx).GetAll()
					if err != nil {
						t.Fatal(err)
					}
					for _, row := range rows {
						state[row.Ref.Path] = row.UpdateTime
					}
				}
				return state
			}
			t.Run("create"+scope.name+"AuditExport", func(t *testing.T) {
				id := uuid.NewString()
				path := scope.url + "/audit-exports/" + id
				request := func() *http.Request {
					r := httptest.NewRequest("PUT", path, strings.NewReader(string(body)))
					r.Header.Set("Content-Type", "application/json")
					r.Header.Set("Authorization", "Bearer fixture")
					return r
				}
				before := snapshot()
				first := httptest.NewRecorder()
				initial.ServeHTTP(first, request())
				if first.Code != 403 || !strings.Contains(first.Body.String(), `"forbidden"`) || !maps.Equal(before, snapshot()) {
					t.Fatalf("initial denial: %d %s", first.Code, first.Body)
				}
				mux := http.NewServeMux()
				session := &deliveryActor{id: owner}
				session.beforeDelivery = func() { session.id = outsider }
				registerAudit(mux, session, db, root.ID, orgs, members)
				switched := httptest.NewRecorder()
				mux.ServeHTTP(switched, request())
				if switched.Code != 403 || !strings.Contains(switched.Body.String(), `"forbidden"`) || strings.Contains(switched.Body.String(), id) || strings.Contains(switched.Body.String(), `"count"`) {
					t.Fatalf("delivery denial: %d %s", switched.Code, switched.Body)
				}
				row, err := scope.ref.Collection("auditExports").Doc(id).Get(ctx)
				if err != nil || row.Data()["actor"] != owner {
					t.Fatal(row, err)
				}
				after := snapshot()
				delete(after, row.Ref.Path)
				if !maps.Equal(before, after) {
					t.Fatal("unexpected effect beyond authorized export")
				}
				replay := call(owner, "PUT", path, string(body), 200)
				var receipt publicapi.AuditExport
				if err := json.Unmarshal(replay.Body.Bytes(), &receipt); err != nil || receipt.Id != id || receipt.Count != 1 {
					t.Fatal(receipt, err)
				}
				again, err := row.Ref.Get(ctx)
				if err != nil || !row.UpdateTime.Equal(again.UpdateTime) {
					t.Fatal("duplicate archive", err)
				}
			})
			for _, op := range []struct{ id, path string }{{"list" + scope.name + "AuditLog", scope.url + "/audit-log?action=deleted"}, {"download" + scope.name + "AuditExport", exported}} {
				t.Run(op.id, func(t *testing.T) {
					before := snapshot()
					initialDenied := httptest.NewRecorder()
					initialReq := httptest.NewRequest("GET", op.path, nil)
					initialReq.Header.Set("Authorization", "Bearer fixture")
					initial.ServeHTTP(initialDenied, initialReq)
					if initialDenied.Code != 403 || !strings.Contains(initialDenied.Body.String(), `"forbidden"`) || strings.Contains(initialDenied.Body.String(), repo.ID) {
						t.Fatal(initialDenied.Code, initialDenied.Body)
					}
					res := call(owner, "GET", op.path, "", 200)
					var page publicapi.AuditPage
					if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil || len(page.Events) != 1 {
						t.Fatal(page, err)
					}
					event := page.Events[0]
					if event.PreviousStatus == nil || *event.PreviousStatus != "ACTIVE" || event.Status == nil || *event.Status != "DELETED" || event.Revision == nil || *event.Revision != 4 || event.Resource != repo.ID {
						t.Fatalf("incomplete lifecycle response: %+v", event)
					}
					denied := call(outsider, "GET", op.path, "", 404)
					if strings.Contains(denied.Body.String(), repo.ID) || strings.Contains(denied.Body.String(), "previousStatus") || strings.Contains(denied.Body.String(), owner) || strings.Contains(denied.Body.String(), `"events"`) {
						t.Fatal(denied.Body.String())
					}
					mux := http.NewServeMux()
					session := &deliveryActor{id: owner}
					session.beforeDelivery = func() { session.id = outsider }
					registerAudit(mux, session, db, root.ID, orgs, members)
					switched := httptest.NewRecorder()
					mux.ServeHTTP(switched, httptest.NewRequest("GET", op.path, nil))
					if switched.Code != 403 || !strings.Contains(switched.Body.String(), `"forbidden"`) || strings.Contains(switched.Body.String(), repo.ID) || strings.Contains(switched.Body.String(), "previousStatus") || strings.Contains(switched.Body.String(), `"events"`) {
						t.Fatalf("switched actor: %d %s", switched.Code, switched.Body)
					}
					if !maps.Equal(before, snapshot()) {
						t.Fatal("read changed a receipt, export, tombstone, or governance denial")
					}
				})
			}
			if _, err := policy.Delete(ctx); err != nil {
				t.Fatal(err)
			}
		}
	})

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
