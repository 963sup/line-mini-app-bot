package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	enterprisedb "github.com/963sup/line-mini-app-bot/internal/business/enterprise/adapter/firestore"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	membershiphttp "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/http"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/application"
	teamdb "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/firestore"
	teamdomain "github.com/963sup/line-mini-app-bot/internal/business/team/domain"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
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
	store := membershipdb.Store{DB: db, Channel: root.ID, EnterpriseScope: enterprisedb.MembershipScope, TeamParent: teamdb.MembershipParent}
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return store.OpenTeamMembership(tx, root, team, "enterprise", enterprise, owner, maintainer)
	}); err != nil {
		t.Fatal(err)
	}
	muxFor := func(actor string) *http.ServeMux {
		mux := http.NewServeMux()
		httpapi.RegisterMembership(mux, membershiphttp.Handler{
			Auth: repositoryTestActor(actor), TeamRoster: store.TeamRoster,
			TeamMembers: &membershipapp.TeamMembers{Store: store, CanManage: teamdomain.CanManageMember},
		})
		return mux
	}
	path := "/api/v1/teams/" + team + "/members"
	request := func(mux *http.ServeMux, method, path, body string, want int) *httptest.ResponseRecorder {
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
	request(maintainerMux, http.MethodGet, path, "", http.StatusOK)
	grant := `{"role":"member","expectedVersion":0,"requestId":"33333333-3333-4333-8333-333333333333"}`
	request(maintainerMux, http.MethodPut, path+"/"+target, grant, http.StatusNoContent)
	if _, err := parentRef(maintainer).Update(ctx, []firestore.Update{{Path: "status", Value: "removed"}}); err != nil {
		t.Fatal(err)
	}
	request(maintainerMux, http.MethodGet, path, "", http.StatusNotFound)
	request(maintainerMux, http.MethodPut, path+"/"+target, grant, http.StatusNotFound)
	remove := `{"role":"removed","expectedVersion":1,"requestId":"44444444-4444-4444-8444-444444444444"}`
	request(maintainerMux, http.MethodPut, path+"/"+target, remove, http.StatusNotFound)
	rosterResponse := request(muxFor(owner), http.MethodGet, path, "", http.StatusOK)
	var roster publicapi.TeamRoster
	if err := json.Unmarshal(rosterResponse.Body.Bytes(), &roster); err != nil {
		t.Fatal(err)
	}
	for _, member := range roster.Members {
		if member.UserId != nil && *member.UserId == target && member.Active && member.Role == "member" && member.Version == 1 {
			return
		}
	}
	t.Fatalf("target membership changed after denied request: %s", rosterResponse.Body)
}
