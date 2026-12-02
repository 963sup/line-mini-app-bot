package membershipdb

import (
	membershiphttp "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/http"
	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/domain"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/firestore"

	"cloud.google.com/go/firestore"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/application"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
)

type memberRequestActor string

func (a memberRequestActor) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	return string(a), "", true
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
	store := Store{DB: db, Channel: uuid.NewString(), OrganizationScope: orgdb.MembershipScope, OwnerRevision: orgdb.OwnerRevision}
	root := db.Collection("channels").Doc(store.Channel)
	orgStore := orgdb.Store{DB: store.DB, Channel: store.Channel, OpenOrganization: OpenOrganization}
	resource, err := orgStore.Create(ctx, "owner", "Org")
	if err != nil {
		t.Fatal(err)
	}
	org := root.Collection("organizations").Doc(resource.ID)
	service := membershipapp.Service{Store: store, Code: func(_, event string) string { return event }}
	code, err := service.Invite(ctx, "owner", "issue-event", org.ID)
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
	if err != nil || len(audits) != 1 {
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
	store := Store{DB: db, Channel: uuid.NewString(), OrganizationScope: orgdb.MembershipScope, OwnerRevision: orgdb.OwnerRevision}
	root := db.Collection("channels").Doc(store.Channel)
	org := root.Collection("organizations").Doc(uuid.NewString())
	if _, err := org.Create(ctx, map[string]any{"ownerUserId": "owner", "memberUserIds": []string{"stale"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", org.ID)).Create(ctx, map[string]any{"ownerUserId": "owner", "membershipOwnerVersion": 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := relationshipRef(root, "organization", org.ID, "owner").Create(ctx, map[string]any{"resourceType": "organization", "resourceId": org.ID, "userId": "owner", "status": "active", "role": "member", "generation": 1, "version": 1}); err != nil {
		t.Fatal(err)
	}
	service := membershipapp.Service{Store: store, Code: func(_, event string) string { return event }}
	if _, err := service.ListMembers(ctx, "stale", org.ID); err == nil {
		t.Fatal("legacy array granted access")
	}
	for generation, event := range []string{"first", "second"} {
		code, err := service.Invite(ctx, "owner", event, org.ID)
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
		if generation == 0 {
			if err := service.EndMembership(ctx, "member", org.ID, "", event); err != nil {
				t.Fatal(err)
			}
		} else {
			for _, actor := range []string{"member", "owner"} {
				mux := http.NewServeMux()
				httpapi.RegisterMembership(mux, membershiphttp.Handler{Service: &service, Auth: memberRequestActor(actor)})
				r := httptest.NewRequest("DELETE", "/api/v1/organizations/"+org.ID+"/members/"+membershipdomain.MemberRef(org.ID, "member"), nil)
				r.Header.Set("Idempotency-Key", event)
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, r)
				if actor == "member" {
					if w.Code != 404 {
						t.Fatalf("member removal: %d %s", w.Code, w.Body.String())
					}
					current, err := snap.Ref.Get(ctx)
					if err != nil || !current.UpdateTime.Equal(snap.UpdateTime) {
						t.Fatal("denied removal changed relationship", err)
					}
				} else if w.Code != 204 {
					t.Fatalf("owner removal: %d %s", w.Code, w.Body.String())
				}
			}
		}
		if _, err := service.ListMembers(ctx, "member", org.ID); err == nil {
			t.Fatal("removed member retains access")
		}
	}
}
