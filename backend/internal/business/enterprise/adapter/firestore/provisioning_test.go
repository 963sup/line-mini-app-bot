package enterprisedb_test

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/command"
	enterprise "github.com/963sup/line-mini-app-bot/internal/business/enterprise/domain"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	enterprisedb "github.com/963sup/line-mini-app-bot/internal/business/enterprise/adapter/firestore"
	enterprisehttp "github.com/963sup/line-mini-app-bot/internal/business/enterprise/adapter/http"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
)

type provisioningAuth struct{ actor string }

func (a provisioningAuth) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	return a.actor, "", true
}

func TestProvisioningReplayRevalidatesLifecycle(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "enterprise-provisioning-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	actor := "U" + strings.Repeat("a", 32)
	for _, tc := range []struct {
		name, mode                            string
		disabled, revoked, otherOwner, scalar bool
		status                                int
	}{
		{name: "existing default legacy", status: 200},
		{name: "explicit legacy", mode: "legacy", status: 200},
		{name: "scalar owner compatibility", scalar: true, status: 200},
		{name: "disabled enterprise", disabled: true, status: 403},
		{name: "formal membership cannot use stale owners", mode: "membership", status: 403},
		{name: "unknown membership mode", mode: "future", status: 403},
		{name: "ownership changed", otherOwner: true, status: 403},
		{name: "entitlement revoked", revoked: true, status: 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := db.Collection("channels").Doc(uuid.NewString())
			id := uuid.NewString()
			owner := actor
			if tc.otherOwner {
				owner = "U" + strings.Repeat("b", 32)
			}
			data := map[string]any{"name": "Existing enterprise", "disabled": tc.disabled, "membershipMode": tc.mode}
			if tc.scalar {
				data["ownerUserId"] = owner
			} else {
				data["ownerUserIds"] = []string{owner}
			}
			enterprise := root.Collection("enterprises").Doc(id)
			grant := root.Collection("enterpriseEntitlements").Doc(firestorekey.Digest([]byte(actor)))
			if _, err := enterprise.Set(ctx, data); err != nil {
				t.Fatal(err)
			}
			if _, err := grant.Set(ctx, map[string]any{"enabled": !tc.revoked, "enterpriseId": id}); err != nil {
				t.Fatal(err)
			}
			before, err := enterprise.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			grantBefore, err := grant.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			handler := enterprisehttp.Handler{Store: enterprisedb.Store{DB: db, Channel: root.ID}, Auth: provisioningAuth{actor}}
			request := httptest.NewRequest(http.MethodPost, "/api/v1/enterprises", strings.NewReader(`{"name":"Retry name"}`))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.CreateEnterprise(response, request)
			if response.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", response.Code, tc.status, response.Body)
			}
			var body struct {
				ID, Name string
				Error    struct{ Code string }
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if tc.status == 200 {
				if body.ID != id || body.Name != "Existing enterprise" {
					t.Fatalf("replay changed result: %s", response.Body)
				}
			} else if body.ID != "" || body.Error.Code != "forbidden" {
				t.Fatalf("denial exposed result or changed code: %s", response.Body)
			}
			after, err := enterprise.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			grantAfter, err := grant.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			docs, err := root.Collection("enterprises").Documents(ctx).GetAll()
			if err != nil || len(docs) != 1 || !before.UpdateTime.Equal(after.UpdateTime) || !grantBefore.UpdateTime.Equal(grantAfter.UpdateTime) {
				t.Fatalf("replay mutated resources or entitlement: %v", err)
			}
		})
	}
}

func TestConcurrentOwnerDeparturesPreserveOneOwner(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-enterprise-governance")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	root := client.Collection("channels").NewDoc()
	id := uuid.NewString()
	a, b := "U"+strings.Repeat("a", 32), "U"+strings.Repeat("b", 32)
	err = client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := tx.Create(root.Collection("enterprises").Doc(id), map[string]any{"membershipMode": "membership"}); err != nil {
			return err
		}
		if err := membershipdb.OpenEnterprise(tx, root, id, a); err != nil {
			return err
		}
		return membershipdb.OpenEnterprise(tx, root, id, b)
	})
	if err != nil {
		t.Fatal(err)
	}
	store := enterprisedb.Store{DB: client, Channel: root.ID, Role: membershipdb.EnterpriseRole, WriteRole: membershipdb.WriteEnterpriseRole, OtherOwner: membershipdb.HasOtherEnterpriseOwner}
	type outcome struct {
		actor string
		err   error
	}
	done := make(chan outcome, 2)
	for _, actor := range []string{a, b} {
		go func() {
			done <- outcome{actor, store.SetMemberRole(ctx, command.MemberChange{EnterpriseID: id, Actor: actor, Target: actor, Role: "removed", RequestID: "leave"})}
		}()
	}
	var survivor, removed string
	for range 2 {
		result := <-done
		switch {
		case result.err == nil:
			removed = result.actor
		case errors.Is(result.err, enterprise.ErrMembershipConflict):
			survivor = result.actor
		default:
			t.Fatal(result.err)
		}
	}
	if survivor == "" || removed == "" {
		t.Fatalf("survivor=%q removed=%q", survivor, removed)
	}
	cmd := command.MemberChange{EnterpriseID: id, Actor: survivor, Target: survivor, Role: "member", RequestID: "demote", ExpectedVersion: 1}
	if err := store.SetMemberRole(ctx, cmd); !errors.Is(err, enterprise.ErrLastOwner) {
		t.Fatalf("last owner demotion: %v", err)
	}
	cmd.Target, cmd.RequestID = removed, "rejoin"
	if err := store.SetMemberRole(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	ref := root.Collection("memberships").Doc(firestorekey.Encode("enterprise", id, removed))
	doc, err := ref.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Data()["generation"] != int64(2) || doc.Data()["role"] != "member" {
		t.Fatalf("unexpected rejoin: %v", doc.Data())
	}
}
