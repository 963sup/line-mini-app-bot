package bootstrap

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	browser "github.com/963sup/line-mini-app-bot/internal/transport/http/browser"
	"github.com/google/uuid"
)

func TestInvitationHTTPGovernance(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "invitation-http")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	owner, target, extra := uuid.NewString(), uuid.NewString(), uuid.NewString()
	seedRepositoryTestAccounts(t, db, owner, target, extra)
	handle := publishInvitee(t, db, target)
	other := publishInvitee(t, db, extra)
	active := identitycomposition.ActiveAccountLookup(db)
	members := newMembershipStore(db, root.ID, active)
	orgs := orgcomposition.New(db, root.ID, orgcomposition.Dependencies{ActiveAccount: active, OpenOrganization: membershipdb.OpenOrganization, FormalRoster: membershipdb.OrganizationRoster, OrganizationMember: members.OrganizationMember, ParentIDs: membershipdb.ParentIDs})
	org, err := orgs.Create(ctx, owner, "Invitation matrix")
	if err != nil {
		t.Fatal(err)
	}
	repos := newRepositoryRuntime(db, root.ID, repositoryDependencies(db, root.ID, orgs))
	members.BindRepositoryInvitations(repos.RepositoryInvitationAuthority, repos.AcceptRepositoryInvitation, repos.HasAcceptedRepositoryInvitation)
	inv := members.Invitations("fixture")
	muxes := map[string]*http.ServeMux{}
	register := func(actor string) {
		mux := http.NewServeMux()
		muxes[actor] = mux
		auth := repositoryTestActor(actor)
		membershipdb.RegisterHTTP(mux, auth, members, inv, nil)
		orgcomposition.Register(mux, auth, orgcomposition.ErrorResponses(), orgs)
		repocomposition.Register(mux, repos.Repositories, auth)
	}
	for _, actor := range []string{owner, target, extra} {
		register(actor)
	}
	send := func(actor, method, path, key, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		res := httptest.NewRecorder()
		muxes[actor].ServeHTTP(res, req)
		return res
	}
	check := func(t *testing.T, r *httptest.ResponseRecorder, want int) {
		t.Helper()
		if r.Code != want {
			t.Fatalf("status %d want %d: %s", r.Code, want, r.Body)
		}
	}
	list := "/api/v1/organizations/" + org + "/invitations"
	audits := func() int {
		rows, err := root.Collection("membershipAudits").Documents(ctx).GetAll()
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	member := func(actor string) bool {
		var yes bool
		if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			var err error
			yes, err = members.OrganizationMember(tx, root, org, actor)
			return err
		}, firestore.ReadOnly); err != nil {
			t.Fatal(err)
		}
		return yes
	}
	input := fmt.Sprintf(`{"handle":%q}`, handle)
	key := uuid.NewString()
	check(t, send(extra, "POST", list, key, input), 404)
	check(t, send(extra, "GET", list, "", ""), 404)
	check(t, send(owner, "POST", list, key, `{"handle":"absent"}`), 404)
	if audits() != 0 {
		t.Fatal("denied request created audit")
	}
	issued := send(owner, "POST", list, key, input)
	check(t, issued, 200)
	again := send(owner, "POST", list, key, input)
	check(t, again, 200)
	if again.Body.String() != issued.Body.String() {
		t.Fatal("issue replay changed secret")
	}
	check(t, send(owner, "POST", list, uuid.NewString(), input), 409)
	secret := issued.Body.String()
	listed := send(owner, "GET", list, "", "")
	check(t, listed, 200)
	var view publicapi.PendingInvitations
	if err := json.Unmarshal(listed.Body.Bytes(), &view); err != nil || len(view.Invitations) != 1 || strings.Contains(listed.Body.String(), target) {
		t.Fatalf("unexpected list %s", listed.Body)
	}
	expires := view.Invitations[0].ExpiresAt
	if remaining := time.Until(expires); remaining < 7*24*time.Hour-time.Minute || remaining > 7*24*time.Hour {
		t.Fatalf("invalid remaining invitation lifetime %v", remaining)
	}
	cancel := list + "/" + view.Invitations[0].Id
	check(t, send(extra, "POST", "/api/v1/invitations/accept", uuid.NewString(), secret), 404)
	check(t, send(extra, "POST", "/api/v1/invitations/decline", "", secret), 404)
	check(t, send(extra, "DELETE", cancel, "", ""), 404)
	if audits() != 1 || member(target) || member(extra) {
		t.Fatal("pending or denied invitation granted membership or created audit")
	}
	start := make(chan struct{})
	statuses := make(chan int, 2)
	go func() { <-start; statuses <- send(owner, "DELETE", cancel, "", "").Code }()
	go func() {
		<-start
		statuses <- send(target, "POST", "/api/v1/invitations/accept", uuid.NewString(), secret).Code
	}()
	close(start)
	a, b := <-statuses, <-statuses
	oneSucceeded := (a == 204 && b == 404) || (a == 404 && b == 204)
	if !oneSucceeded || audits() != 2 {
		t.Fatalf("competing acceptance and cancellation: %d %d, audits %d", a, b, audits())
	}
	// A fresh pending invitation is rejected when its recipient's account is disabled.
	response := send(owner, "POST", list, uuid.NewString(), fmt.Sprintf(`{"handle":%q}`, other))
	check(t, response, 200)
	if _, err := db.Collection("users").Doc(extra).Update(ctx, []firestore.Update{{Path: "state", Value: "disabled"}}); err != nil {
		t.Fatal(err)
	}
	check(t, send(extra, "POST", "/api/v1/invitations/accept", uuid.NewString(), response.Body.String()), 404)
	if audits() != 3 || member(extra) {
		t.Fatal("disabled recipient changed membership or audit")
	}
	if _, err := db.Collection("users").Doc(extra).Update(ctx, []firestore.Update{{Path: "state", Value: "active"}}); err != nil {
		t.Fatal(err)
	}
	check(t, send(extra, "POST", "/api/v1/invitations/decline", "", response.Body.String()), 204)
	if audits() != 4 || member(extra) {
		t.Fatal("decline changed membership or lost audit")
	}
	// Expiration invalidates the old receipt. Reissuing creates a new invitation secret.
	expired := send(owner, "POST", list, uuid.NewString(), fmt.Sprintf(`{"handle":%q}`, other))
	check(t, expired, 200)
	pending := send(owner, "GET", list, "", "")
	check(t, pending, 200)
	if err := json.Unmarshal(pending.Body.Bytes(), &view); err != nil || len(view.Invitations) != 1 {
		t.Fatalf("missing pending invitation %s", pending.Body)
	}
	if _, err := root.Collection("membershipInvitations").Doc(view.Invitations[0].Id).Update(ctx, []firestore.Update{{Path: "ExpiresAt", Value: time.Now().Add(-time.Second)}}); err != nil {
		t.Fatal(err)
	}
	check(t, send(extra, "POST", "/api/v1/invitations/accept", uuid.NewString(), expired.Body.String()), 404)
	renewed := send(owner, "POST", list, uuid.NewString(), fmt.Sprintf(`{"handle":%q}`, other))
	check(t, renewed, 200)
	if renewed.Body.String() == expired.Body.String() {
		t.Fatal("renewal reused expired secret")
	}
	check(t, send(extra, "POST", "/api/v1/invitations/accept", uuid.NewString(), expired.Body.String()), 404)
	check(t, send(extra, "POST", "/api/v1/invitations/decline", "", renewed.Body.String()), 204)
	if audits() != 7 || member(extra) {
		t.Fatal("expiration and renewal wrote unexpected records")
	}
	if out := os.Getenv("MINIAPP_BROWSER_EXPORT"); out != "" {
		t.Setenv("FRONTEND_DIR", out)
		serve := func(actor string) *httptest.Server {
			mux := muxes[actor]
			mux.HandleFunc("GET /api/v1/miniapp/config", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if _, err := fmt.Fprint(w, `{"liffId":"fixture"}`); err != nil {
					t.Error(err)
				}
			})
			mux.HandleFunc("POST /api/v1/session", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if _, err := fmt.Fprintf(w, `{"user":{"userId":%q,"displayName":"Fixture"},"csrfToken":%q,"expiresAt":%q}`, actor, strings.Repeat("c", 43), time.Now().Add(time.Hour).Format(time.RFC3339)); err != nil {
					t.Error(err)
				}
			})
			if err := browser.Register(mux); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewTLSServer(mux)
			t.Cleanup(server.Close)
			return server
		}
		cmd := exec.CommandContext(ctx, "python3", "testdata/invitations_browser.py", serve(owner).URL, serve(extra).URL, org, other)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if !member(extra) || audits() != 13 {
			t.Fatal("browser acceptance failed to commit membership and receipts")
		}
	}
	t.Run("organization_and_repository_recheck_demoted_issuer", func(t *testing.T) {
		recipient, successor := uuid.NewString(), uuid.NewString()
		seedRepositoryTestAccounts(t, db, recipient, successor)
		recipientHandle := publishInvitee(t, db, recipient)
		register(recipient)
		register(successor)
		const repoID = "11991199119911991199119911991199"
		if err := repos.CreateRepository(ctx, owner, repoID, "Private invitation test", "ORGANIZATION", org, "create-repo-test"); err != nil {
			t.Fatal(err)
		}
		if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			return membershipdb.OpenOrganization(tx, root, org, successor)
		}); err != nil {
			t.Fatal(err)
		}
		owners := "/api/v1/organizations/" + org + "/owners/"
		check(t, send(owner, "PUT", owners+membership.MemberRef(org, successor)+"?expectedRevision=1", "", ""), 204)
		repoPath := "/api/v1/repositories/" + repoID
		createRepo := fmt.Sprintf(`{"handle":%q,"role":"read"}`, recipientHandle)
		createOrg := fmt.Sprintf(`{"handle":%q}`, recipientHandle)
		a := send(owner, "POST", list, uuid.NewString(), createOrg)
		check(t, a, 200)
		b := send(owner, "POST", repoPath+"/invitations", uuid.NewString(), createRepo)
		check(t, b, 200)
		check(t, send(successor, "DELETE", owners+membership.MemberRef(org, owner)+"?expectedRevision=2", "", ""), 204)
		roots := []*firestore.DocumentRef{root, db.Collection("users").Doc(owner), db.Collection("users").Doc(recipient), db.Collection("users").Doc(successor)}
		before := invitationDocuments(t, roots...)
		for _, secret := range []string{a.Body.String(), b.Body.String()} {
			denied := send(recipient, "POST", "/api/v1/invitations/accept", uuid.NewString(), secret)
			check(t, denied, 404)
			if strings.Contains(denied.Body.String(), recipient) || strings.Contains(denied.Body.String(), owner) || strings.Contains(denied.Body.String(), org) {
				t.Fatal("denial exposed account or scope")
			}
		}
		check(t, send(owner, "POST", list, uuid.NewString(), createOrg), 404)
		check(t, send(owner, "POST", repoPath+"/invitations", uuid.NewString(), createRepo), 404)
		check(t, send(recipient, "GET", repoPath, "", ""), 404)
		if member(recipient) || !maps.Equal(before, invitationDocuments(t, roots...)) {
			t.Fatal("denied operation changed channel or account documents")
		}

		// A new authorized issuer can offer access to just the selected repository.
		fresh := send(successor, "POST", repoPath+"/invitations", uuid.NewString(), createRepo)
		check(t, fresh, 200)
		receipt := uuid.NewString()
		check(t, send(recipient, "POST", "/api/v1/invitations/accept", receipt, fresh.Body.String()), 204)
		check(t, send(recipient, "GET", repoPath, "", ""), 200)
		if member(recipient) {
			t.Fatal("repository invitation created organization membership")
		}
		before = invitationDocuments(t, roots...)
		check(t, send(recipient, "POST", "/api/v1/invitations/accept", receipt, fresh.Body.String()), 204)
		if !maps.Equal(before, invitationDocuments(t, roots...)) {
			t.Fatal("valid acceptance replay changed durable records")
		}
		collab := repoPath + "/collaborations"
		page := send(successor, "GET", collab, "", "")
		check(t, page, 200)
		var grants publicapi.RepositoryCollaborationPage
		if err := json.Unmarshal(page.Body.Bytes(), &grants); err != nil || len(grants.Items) != 1 {
			t.Fatalf("grant list: %s", page.Body)
		}
		check(t, send(successor, "POST", collab+"/"+recipient+"/revoke", "", fmt.Sprintf(`{"expectedVersion":%q,"requestId":%q}`, grants.Items[0].Version, uuid.NewString())), 204)
		before = invitationDocuments(t, roots...)
		check(t, send(recipient, "POST", "/api/v1/invitations/accept", receipt, fresh.Body.String()), 404)
		check(t, send(recipient, "GET", repoPath, "", ""), 404)
		if member(recipient) || !maps.Equal(before, invitationDocuments(t, roots...)) {
			t.Fatal("receipt replay recreated access or emitted a side effect")
		}

		// Issue via the verified LINE transport and decline through the same API as the MINI App.
		var message string
		bot := linetransport.WebhookHandler("fixture", func(_ context.Context, _ string, reply messaging_api.MessageInterface) error {
			message = reply.(*messaging_api.TextMessage).Text
			return nil
		}, linetransport.Dispatch{Commands: []linetransport.Handler{membershipdb.LINEHandler(inv)}, ResolveAccount: func(context.Context, string) (string, error) { return successor, nil }})
		body := fmt.Sprintf(`{"events":[{"type":"message","mode":"active","source":{"type":"user","userId":"Uaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"webhookEventId":%q,"replyToken":"reply","message":{"type":"text","text":%q}}]}`, uuid.NewString(), "邀請庫協作 "+repoID+" "+recipientHandle+" read")
		mac := hmac.New(sha256.New, []byte("fixture"))
		mac.Write([]byte(body))
		request := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(body))
		request.Header.Set("X-Line-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		reply := httptest.NewRecorder()
		bot.ServeHTTP(reply, request)
		_, secret, issued := strings.Cut(message, "\n\n接受邀請 ")
		if reply.Code != 200 || !issued || len(secret) != 43 {
			t.Fatal("private LINE issuance failed", reply.Code, message)
		}
		pending := fmt.Sprintf(`{"code":%q}`, secret)
		check(t, send(recipient, "GET", repoPath, "", ""), 404)
		check(t, send(recipient, "POST", "/api/v1/invitations/decline", "", pending), 204)
		check(t, send(recipient, "POST", "/api/v1/invitations/accept", uuid.NewString(), pending), 404)
		check(t, send(recipient, "GET", repoPath, "", ""), 404)

	})

}

// Compare every stored document, including nested grants, audit facts, indexes, and delivery records.
// DocumentRefs also finds missing parents that own subcollections.
func invitationDocuments(t *testing.T, roots ...*firestore.DocumentRef) map[string]time.Time {
	t.Helper()
	ctx := t.Context()
	stamps := map[string]time.Time{}
	var visit func(*firestore.DocumentRef)
	visit = func(ref *firestore.DocumentRef) {
		doc, err := ref.Get(ctx)
		if err == nil {
			stamps[ref.Path] = doc.UpdateTime
		} else if status.Code(err) != codes.NotFound {
			t.Fatal(err)
		}
		children, err := ref.Collections(ctx).GetAll()
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range children {
			docs, err := c.DocumentRefs(ctx).GetAll()
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range docs {
				visit(d)
			}
		}
	}
	for _, r := range roots {
		visit(r)
	}
	return stamps
}
