package membershipdb

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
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
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	membershiphttp "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/adapter/http"
	membershipline "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/adapter/line"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/application"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/google/uuid"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type memberRequestActor string

func (a memberRequestActor) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	return string(a), "", true
}

func invitationTestStore(db *firestore.Client, channel string) Store {
	store := Store{ResolveProfile: func(_ *firestore.Transaction, _, handle string) (string, error) { return handle, nil }, ActiveAccount: func(_ *firestore.Transaction, user string) (bool, error) { return user != "", nil }, DB: db, Channel: channel, OrganizationScope: orgcomposition.MembershipScope}
	owners := orgcomposition.New(db, channel, orgcomposition.Dependencies{OrganizationMember: store.OrganizationMember})
	store.EffectiveOwners = owners.EffectiveOwners
	return store
}

func TestAcceptRedeliveryPreservesMembershipAndAudit(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-membership")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	store := invitationTestStore(db, uuid.NewString())
	root := db.Collection("channels").Doc(store.Channel)
	orgStore := orgcomposition.New(store.DB, store.Channel, orgcomposition.Dependencies{OpenOrganization: OpenOrganization})
	resource, err := orgStore.Create(ctx, "owner", "Org")
	if err != nil {
		t.Fatal(err)
	}
	org := root.Collection("organizations").Doc(resource)
	service := membershipapp.Service{Store: store, Code: func(_, event string) string { return event }}
	code, err := service.Invite(ctx, "owner", "issue-event", org.ID, "member")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Accept(ctx, "member", "accept-event", code); err != nil {
		t.Fatal(err)
	}
	before, err := org.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Accept(ctx, "member", "accept-event", code); err != nil {
		t.Fatal(err)
	}
	after, err := org.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !before.UpdateTime.Equal(after.UpdateTime) {
		t.Fatal("replayed acceptance changed organization")
	}
	audits, err := root.Collection("membershipAudits").Documents(ctx).GetAll()
	if err != nil || len(audits) != 2 {
		t.Fatalf("audit count=%d err=%v", len(audits), err)
	}
}

func TestFormalInvitationDepartureAndRejoin(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-membership")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	store := invitationTestStore(db, uuid.NewString())
	root := db.Collection("channels").Doc(store.Channel)
	org := root.Collection("organizations").Doc(uuid.NewString())
	if _, err := org.Create(ctx, map[string]any{"createdBy": "owner", "memberUserIds": []string{"stale"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", org.ID)).Create(ctx, map[string]any{"ownerUserIds": []string{"owner"}, "membershipOwnerVersion": 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := relationshipRef(root, "organization", org.ID, "owner").Create(ctx, map[string]any{"resourceType": "organization", "resourceId": org.ID, "userId": "owner", "status": "active", "role": "member", "generation": 1, "version": 1}); err != nil {
		t.Fatal(err)
	}
	service := membershipapp.Service{Store: store, Code: func(_, event string) string { return event }}
	if _, err := service.ListMembers(ctx, "stale", org.ID); err == nil {
		t.Fatal("legacy array granted access")
	}

	requestMembership := func(method, actor, path, key string, want int) *httptest.ResponseRecorder {
		t.Helper()
		mux := http.NewServeMux()
		httpapi.RegisterMembership(mux, membershiphttp.Handler{Service: &service, Auth: memberRequestActor(actor)})
		r := httptest.NewRequest(method, "/api/v1/organizations/"+path, nil)
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s as %s: got %d, want %d: %s", method, path, actor, w.Code, want, w.Body)
		}
		return w
	}
	leave := func(actor, id, key string, want int) {
		t.Helper()
		requestMembership("DELETE", actor, id+"/membership", key, want)
	}
	updated := func(ref *firestore.DocumentRef) time.Time {
		t.Helper()
		doc, err := ref.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return doc.UpdateTime
	}
	for generation, event := range []string{"first", "second"} {
		code, err := service.Invite(ctx, "owner", event, org.ID, "member")
		if err != nil {
			t.Fatal(err)
		}
		if err := service.Accept(ctx, "member", event, code); err != nil {
			t.Fatal(err)
		}
		if err := service.Accept(ctx, "member", event, code); err != nil {
			t.Fatal(err)
		}
		snap, err := relationshipRef(root, "organization", org.ID, "member").Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var relation relationshipRecord
		if err := snap.DataTo(&relation); err != nil || relation.Generation != int64(generation+1) {
			t.Fatalf("generation=%d err=%v", relation.Generation, err)
		}
		if _, err := service.ListMembers(ctx, "member", org.ID); err != nil {
			t.Fatal(err)
		}
		roster := requestMembership("GET", "member", org.ID+"/members", "", 200)
		var people struct {
			Members []struct {
				MemberID  string
				CanRemove bool
			}
		}
		if err := json.Unmarshal(roster.Body.Bytes(), &people); err != nil || len(people.Members) != 2 {
			t.Fatalf("active roster: %s (%v)", roster.Body, err)
		}
		memberIDs := map[string]bool{}
		for _, member := range people.Members {
			if member.CanRemove {
				t.Fatal("ordinary member received removal capability")
			}
			memberIDs[member.MemberID] = true
		}
		if !memberIDs[membership.MemberRef(org.ID, "owner")] || !memberIDs[membership.MemberRef(org.ID, "member")] {
			t.Fatalf("roster lacks organization-scoped member references: %s", roster.Body)
		}

		if generation == 0 {
			organizations := orgcomposition.New(db, store.Channel, orgcomposition.Dependencies{OpenOrganization: OpenOrganization})
			other, err := organizations.Create(ctx, "other-owner", "Other")
			if err != nil {
				t.Fatal(err)
			}
			ownerRef := relationshipRef(root, "organization", org.ID, "owner")
			beforeOwner := updated(ownerRef)
			leave("owner", org.ID, event, 409)
			leave("member", other, event, 404)
			requestMembership("GET", "member", other+"/members", "", 404)
			if _, err := org.Update(ctx, []firestore.Update{{Path: "disabled", Value: true}}); err != nil {
				t.Fatal(err)
			}
			leave("member", org.ID, event, 404)
			requestMembership("GET", "member", org.ID+"/members", "", 404)
			if _, err := org.Update(ctx, []firestore.Update{{Path: "disabled", Value: false}}); err != nil {
				t.Fatal(err)
			}
			if !updated(ownerRef).Equal(beforeOwner) || !updated(snap.Ref).Equal(snap.UpdateTime) {
				t.Fatal("denied exit changed an active membership")
			}
			for _, attempt := range []struct{ org, actor string }{{org.ID, "owner"}, {other, "member"}, {org.ID, "member"}} {
				for _, ref := range []*firestore.DocumentRef{
					root.Collection("membershipAudits").Doc(firestorekey.Encode("departure", attempt.org, attempt.actor, event)),
					root.Collection("organizations").Doc(attempt.org).Collection("membershipDepartures").Doc(firestorekey.Encode(attempt.actor)),
				} {
					if _, err := ref.Get(ctx); status.Code(err) != codes.NotFound {
						t.Fatalf("denied exit left %s: %v", ref.Path, err)
					}
				}
			}
			leave("member", org.ID, event, 204)
			afterExit := updated(snap.Ref)
			leave("member", org.ID, event, 204)
			leave("member", org.ID, "another-request", 404)
			if !updated(snap.Ref).Equal(afterExit) {
				t.Fatal("replay or denied retry changed the removed membership")
			}
		} else {
			leave("member", org.ID, "first", 204)
			if !updated(snap.Ref).Equal(snap.UpdateTime) {
				t.Fatal("replaying the prior exit removed the rejoined membership")
			}
			validRef := membership.MemberRef(org.ID, "member")
			foreignID := uuid.NewString()
			for _, tc := range []struct{ actor, ref, key string }{
				{"member", validRef, "not-owner"},
				{"owner", membership.MemberRef(foreignID, "member"), "foreign-reference"},
			} {
				requestMembership("DELETE", tc.actor, org.ID+"/members/"+tc.ref, tc.key, 404)
				receipt := root.Collection("membershipAudits").Doc(firestorekey.Encode("departure", org.ID, tc.actor, tc.key))
				if _, err := receipt.Get(ctx); status.Code(err) != codes.NotFound {
					t.Fatalf("denied removal left a receipt: %v", err)
				}
			}
			if !updated(snap.Ref).Equal(snap.UpdateTime) {
				t.Fatal("denied removal changed relationship")
			}
			if _, err := org.Update(ctx, []firestore.Update{{Path: "disabled", Value: true}}); err != nil {
				t.Fatal(err)
			}
			requestMembership("DELETE", "owner", org.ID+"/members/"+validRef, "disabled", 404)
			if !updated(snap.Ref).Equal(snap.UpdateTime) {
				t.Fatal("disabled organization removal changed relationship")
			}
			if _, err := org.Update(ctx, []firestore.Update{{Path: "disabled", Value: false}}); err != nil {
				t.Fatal(err)
			}
			requestMembership("DELETE", "owner", org.ID+"/members/"+validRef, event, 204)
			removedAt := updated(snap.Ref)
			requestMembership("DELETE", "owner", org.ID+"/members/"+validRef, event, 204)
			if !removedAt.Equal(updated(snap.Ref)) {
				t.Fatal("replayed removal changed relationship")
			}
			receipt := root.Collection("membershipAudits").Doc(firestorekey.Encode("departure", org.ID, "owner", event))
			receiptAt := updated(receipt)
			if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
				return OpenOrganization(tx, root, org.ID, "new-owner")
			}); err != nil {
				t.Fatal(err)
			}
			ownerState := root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", org.ID))
			if _, err := ownerState.Update(ctx, []firestore.Update{
				{Path: "ownerUserIds", Value: []string{"new-owner"}},
				{Path: "membershipOwnerVersion", Value: 2},
			}); err != nil {
				t.Fatal(err)
			}
			requestMembership("DELETE", "owner", org.ID+"/members/"+validRef, event, 404)
			if !removedAt.Equal(updated(snap.Ref)) || !receiptAt.Equal(updated(receipt)) {
				t.Fatal("revoked owner replay changed relationship or receipt")
			}
		}
		requestMembership("GET", "member", org.ID+"/members", "", 404)
		if _, err := service.ListMembers(ctx, "member", org.ID); err == nil {
			t.Fatal("removed member retains access")
		}
	}
}

func TestInvitationAuthorizationMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-invitation-authority")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const member = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const outsider = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	const secret = "test-channel"
	names := map[string]string{"U" + strings.Repeat("a", 32): owner, "U" + strings.Repeat("b", 32): member, "U" + strings.Repeat("c", 32): outsider}
	text := ""
	setup := func(t *testing.T) (*firestore.DocumentRef, string, string, http.HandlerFunc) {
		t.Helper()
		root := db.Collection("channels").NewDoc()
		store := invitationTestStore(db, root.ID)
		service := membershipapp.Service{Store: store, Code: func(actor, event string) string { return membershipline.InvitationCode(root.ID, secret, actor, event) }}
		org := orgcomposition.New(db, root.ID, orgcomposition.Dependencies{OpenOrganization: OpenOrganization})
		local, err := org.Create(ctx, owner, "Inviting organization")
		if err != nil {
			t.Fatal(err)
		}
		foreign, err := org.Create(ctx, outsider, "Another tenant")
		if err != nil {
			t.Fatal(err)
		}
		handler := linetransport.WebhookHandler(secret, func(_ context.Context, _ string, message messaging_api.MessageInterface) error {
			text = message.(*messaging_api.TextMessage).Text
			return nil
		}, linetransport.Dispatch{Commands: []linetransport.Handler{membershipline.Handler(&service)}, ResolveAccount: func(_ context.Context, subject string) (string, error) {
			if actor, ok := names[subject]; ok {
				return actor, nil
			}
			return "", authentication.ErrAccountDenied
		}})
		return root, local, foreign, handler
	}
	call := func(t *testing.T, handler http.HandlerFunc, actor, event, command string, group bool) string {
		t.Helper()
		text = ""
		subject := "U" + strings.Repeat(actor[:1], 32)
		source := fmt.Sprintf(`{"type":"user","userId":%q}`, subject)
		if group {
			source = fmt.Sprintf(`{"type":"group","groupId":%q,"userId":%q}`, "C"+strings.Repeat("a", 32), subject)
		}
		body := fmt.Sprintf(`{"events":[{"type":"message","mode":"active","source":%s,"webhookEventId":%q,"replyToken":"reply","message":{"type":"text","text":%q}}]}`, source, event, command)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(body))
		r := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(body))
		r.Header.Set("X-Line-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("LINE command failed: %d %s", w.Code, w.Body)
		}
		return text
	}
	snapshot := func(t *testing.T, root *firestore.DocumentRef) map[string]time.Time {
		t.Helper()
		out := make(map[string]time.Time)
		for _, name := range []string{"membershipInvitations", "membershipInvitationTargets", "membershipAudits", "memberships", "organizations", "resourceMembershipStates"} {
			docs, err := root.Collection(name).Documents(ctx).GetAll()
			if err != nil {
				t.Fatal(err)
			}
			for _, doc := range docs {
				out[doc.Ref.Path] = doc.UpdateTime
			}
		}
		return out
	}
	issue := func(t *testing.T, handler http.HandlerFunc, organization, event string) string {
		t.Helper()
		msg := call(t, handler, owner, event, "邀請加入 "+organization+" "+member, false)
		_, code, ok := strings.Cut(msg, "\n\n接受邀請 ")
		if !ok || len(code) != 43 {
			t.Fatalf("missing private invitation: %s", msg)
		}
		return code
	}
	ownerState := func(root *firestore.DocumentRef, organization string) *firestore.DocumentRef {
		return root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", organization))
	}
	const denied = "這筆邀請無法操作"
	t.Run("issue", func(t *testing.T) {
		root, local, foreign, handler := setup(t)
		before := snapshot(t, root)
		if msg := call(t, handler, outsider, "foreign", "邀請加入 "+local+" "+member, false); !strings.Contains(msg, denied) {
			t.Fatalf("foreign tenant issued a code: %s", msg)
		}
		if msg := call(t, handler, owner, "not-private", "邀請加入 "+local+" "+member, true); msg != "" {
			t.Fatalf("issued an invitation in a group: %s", msg)
		}
		if !maps.Equal(before, snapshot(t, root)) {
			t.Fatal("denied invite modified data")
		}
		code := issue(t, handler, local, "issue")
		stable := snapshot(t, root)
		if issue(t, handler, local, "issue") != code || len(stable) != len(before)+3 || !maps.Equal(stable, snapshot(t, root)) {
			t.Fatal("replayed invite created a different record")
		}
		if msg := call(t, handler, owner, "issue", "邀請加入 "+foreign+" "+member, false); !strings.Contains(msg, denied) {
			t.Fatalf("an invitation crossed tenants: %s", msg)
		}
		if _, err := root.Collection("organizations").Doc(local).Update(ctx, []firestore.Update{{Path: "disabled", Value: true}}); err != nil {
			t.Fatal(err)
		}
		stable = snapshot(t, root)
		if msg := call(t, handler, owner, "issue", "邀請加入 "+local+" "+member, false); !strings.Contains(msg, denied) || !maps.Equal(stable, snapshot(t, root)) {
			t.Fatalf("disabled organization produced an invitation: %s", msg)
		}
	})

	t.Run("accept", func(t *testing.T) {
		root, local, foreign, handler := setup(t)
		stale := issue(t, handler, local, "before-owner-change")
		if _, err := ownerState(root, local).Update(ctx, []firestore.Update{{Path: "membershipOwnerVersion", Value: firestore.Increment(1)}}); err != nil {
			t.Fatal(err)
		}
		before := snapshot(t, root)
		if msg := call(t, handler, member, "old", "接受邀請 "+stale, false); !strings.Contains(msg, denied) || !maps.Equal(before, snapshot(t, root)) {
			t.Fatalf("old owner generation admitted a member: %s", msg)
		}
		code := issue(t, handler, local, "current-invitation")
		before = snapshot(t, root)
		if msg := call(t, handler, member, "group", "接受邀請 "+code, true); msg != "" || !maps.Equal(before, snapshot(t, root)) {
			t.Fatal("group acceptance wrote before authentic private confirmation")
		}
		if msg := call(t, handler, member, "accept", "接受邀請 "+code, false); msg != "已接受邀請。" {
			t.Fatalf("accept: %s", msg)
		}
		stable := snapshot(t, root)
		if len(stable) != len(before)+2 || stable[relationshipRef(root, "organization", local, member).Path].IsZero() || !stable[relationshipRef(root, "organization", foreign, member).Path].IsZero() {
			t.Fatal("acceptance did not commit scoped relationship and audit")
		}
		if msg := call(t, handler, member, "accept", "接受邀請 "+code, false); msg != "已接受邀請。" {
			t.Fatalf("same accepting event lost its outcome: %s", msg)
		}
		if msg := call(t, handler, outsider, "different-account", "接受邀請 "+code, false); !strings.Contains(msg, denied) || !maps.Equal(stable, snapshot(t, root)) {
			t.Fatalf("used invitation admitted another account: %s", msg)
		}
	})

	t.Run("only_target_can_decline_or_accept", func(t *testing.T) {
		root, local, _, handler := setup(t)
		code := issue(t, handler, local, "for-member")
		before := snapshot(t, root)
		for _, cmd := range []string{"接受邀請 ", "拒絕邀請 "} {
			if msg := call(t, handler, outsider, "leaked", cmd+code, false); !strings.Contains(msg, denied) || !maps.Equal(before, snapshot(t, root)) {
				t.Fatalf("leaked code changed state: %s", msg)
			}
		}
		if msg := call(t, handler, member, "decline", "拒絕邀請 "+code, false); msg != "已拒絕邀請。" {
			t.Fatal(msg)
		}
		stable := snapshot(t, root)
		if msg := call(t, handler, member, "replay", "拒絕邀請 "+code, false); msg != "已拒絕邀請。" || !maps.Equal(stable, snapshot(t, root)) {
			t.Fatal(msg)
		}
		if msg := call(t, handler, member, "late", "接受邀請 "+code, false); !strings.Contains(msg, denied) || !maps.Equal(stable, snapshot(t, root)) {
			t.Fatal(msg)
		}
	})

	t.Run("revoke", func(t *testing.T) {
		root, local, _, handler := setup(t)
		code := issue(t, handler, local, "revoke-target")
		before := snapshot(t, root)
		if msg := call(t, handler, outsider, "foreign-revoke", "撤銷邀請 "+code, false); !strings.Contains(msg, denied) || !maps.Equal(before, snapshot(t, root)) {
			t.Fatalf("another tenant revoked the invitation: %s", msg)
		}
		if msg := call(t, handler, owner, "revoke", "撤銷邀請 "+code, false); msg != "已撤銷邀請。" {
			t.Fatalf("revoke: %s", msg)
		}
		stable := snapshot(t, root)
		if len(stable) != len(before)+1 || maps.Equal(stable, before) {
			t.Fatal("revocation changed an unexpected number of rows or failed to save")
		}
		if msg := call(t, handler, owner, "revoke", "撤銷邀請 "+code, false); msg != "已撤銷邀請。" {
			t.Fatalf("replay: %s", msg)
		}
		if msg := call(t, handler, member, "blocked", "接受邀請 "+code, false); !strings.Contains(msg, denied) || !maps.Equal(stable, snapshot(t, root)) {
			t.Fatalf("revoked invitation affected membership: %s", msg)
		}
	})
}
