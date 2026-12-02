package teamdb

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	enterprisecomposition "github.com/963sup/line-mini-app-bot/internal/business/enterprise/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"

	"cloud.google.com/go/firestore"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	grouphttp "github.com/963sup/line-mini-app-bot/internal/business/team/internal/adapter/http/group"
	teamapp "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

func TestTeamWritesRequireActiveLifecycle(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	db, err := firestore.NewClient(ctx, "team-lifecycle-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	root := db.Collection("channels").NewDoc()
	orgID, entID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	actor, teamID := "owner", "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	for collection, id := range map[string]string{"organizations": orgID, "enterprises": entID} {
		if _, err = root.Collection(collection).Doc(id).Set(ctx, map[string]any{"enterpriseId": entID}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return membershipdb.OpenEnterprise(tx, root, entID, actor)
	}); err != nil {
		t.Fatal(err)
	}
	readers := membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope, EnterpriseScope: enterprisecomposition.MembershipScope, TeamParent: MembershipParent}
	qualification := membershipdb.New(db, root.ID, readers)
	owners := orgcomposition.New(db, root.ID, orgcomposition.Dependencies{OrganizationMember: qualification.OrganizationMember})
	readers.EffectiveOwners = owners.EffectiveOwners
	memberships := membershipdb.New(db, root.ID, readers)
	store := Store{OrganizationScope: orgcomposition.ResourceScope, EnterpriseScope: enterprisecomposition.ResourceScope, DB: db, Channel: root.ID, EnterpriseRole: memberships.EnterpriseRole, TeamMember: memberships.TeamMember}
	ref := root.Collection("teams").Doc(teamID)
	link := root.Collection("organizations").Doc(orgID).Collection("enterpriseTeams").Doc(teamID)
	for _, tc := range []struct {
		status   string
		disabled bool
		allowed  bool
	}{{"ACTIVE", false, true}, {"INACTIVE", false, false}, {"ACTIVE", true, false}, {"", false, false}} {
		t.Run(tc.status+map[bool]string{true: "-disabled"}[tc.disabled], func(t *testing.T) {
			_, err := ref.Set(ctx, map[string]any{"status": tc.status, "disabled": tc.disabled, "managementScope": "enterprise", "managementId": entID})
			if err != nil {
				t.Fatal(err)
			}
			for _, assigned := range []bool{true, false} {
				err = teamapp.AssignEnterpriseTeam(ctx, store, actor, orgID, teamID, assigned)
				if tc.allowed && err != nil || !tc.allowed && !errors.Is(err, teamapp.ErrAssignmentNotFound) {
					t.Fatalf("assignment %v lifecycle: %v", assigned, err)
				}
			}
			if _, err := link.Get(ctx); err == nil {
				t.Fatal("removed or rejected assignment unexpectedly persists")
			}
		})
	}
	if _, err := ref.Set(ctx, map[string]any{
		"name": "team", "status": "ACTIVE", "managementScope": "enterprise", "managementId": entID,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return memberships.OpenTeamMembership(tx, root, teamID, "enterprise", entID, actor, actor)
	}); err != nil {
		t.Fatal(err)
	}
	for _, assigned := range []bool{true, false} {
		if err := teamapp.AssignEnterpriseTeam(ctx, store, actor, orgID, teamID, assigned); err != nil {
			t.Fatal(err)
		}
		if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			teams, err := store.EnterpriseTeams(tx, root, actor, entID, false, []enterprisedto.Link{{ID: orgID}})
			if err != nil {
				return err
			}
			if assigned && (len(teams) != 1 || teams[0].ID != teamID) || !assigned && len(teams) != 0 {
				t.Fatalf("organization-scoped catalog after assignment=%v: %+v", assigned, teams)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := ref.Set(ctx, map[string]any{
		"status": "ACTIVE", "managementScope": "enterprise", "managementId": "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
	}); err != nil {
		t.Fatal(err)
	}
	if err := teamapp.AssignEnterpriseTeam(ctx, store, actor, orgID, teamID, true); !errors.Is(err, teamapp.ErrAssignmentNotFound) {
		t.Fatalf("assignment across enterprises: %v", err)
	}
	if _, err := link.Get(ctx); err == nil {
		t.Fatal("cross-enterprise assignment unexpectedly persists")
	}
}

type catalogActor string

func (a catalogActor) Authenticate(w http.ResponseWriter, _ *http.Request) (string, string, bool) {
	if a == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return "", "", false
	}
	return string(a), "", true
}

func TestGroupReadAuthorizationMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "team-catalog-matrix")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	root := db.Collection("channels").NewDoc()
	const parent = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const foreign = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const team = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	roomID := "C" + strings.Repeat("d", 32)
	room := root.Collection("teamLineGroups").Doc(roomID)
	teamRef := root.Collection("teams").Doc(team)
	parentRef := root.Collection("enterprises").Doc(parent)
	relation := root.Collection("memberships").Doc(firestorekey.Encode("enterprise", parent, "reader"))
	members := membershipdb.New(db, root.ID, membershipdb.ResourceReaders{EnterpriseScope: enterprisecomposition.MembershipScope})
	err = db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		for _, id := range []string{parent, foreign} {
			if err := tx.Create(root.Collection("enterprises").Doc(id), map[string]any{"name": id}); err != nil {
				return err
			}
		}
		if err := membershipdb.OpenEnterprise(tx, root, parent, "reader"); err != nil {
			return err
		}
		if err := membershipdb.OpenEnterprise(tx, root, foreign, "outsider"); err != nil {
			return err
		}
		if err := tx.Create(teamRef, map[string]any{"groupId": roomID, "name": "Team matrix", "status": "ACTIVE", "managementScope": "enterprise", "managementId": parent}); err != nil {
			return err
		}
		return tx.Create(room, map[string]any{"teamId": team})
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return members.OpenTeamMembership(tx, root, team, "enterprise", parent, "reader", "reader")
	}); err != nil {
		t.Fatal(err)
	}
	catalog := GroupCatalog{Store: Store{DB: db, Channel: root.ID, TeamMember: members.TeamMember}, Candidates: membershipdb.TeamCandidates}
	for _, tc := range []struct {
		name  string
		actor catalogActor
		want  bool
	}{
		{"member", "reader", true},
		{"foreign_enterprise", "outsider", false},
		{"anonymous", "", false},
		{"disabled", "reader", false},
		{"revoked_parent", "reader", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
			if tc.name == "revoked_parent" {
				if _, err := relation.Update(ctx, []firestore.Update{{Path: "status", Value: "removed"}}); err != nil {
					t.Fatal(err)
				}
			}
			mux := http.NewServeMux()
			grouphttp.Register(mux, catalog, tc.actor)
			docs := []*firestore.DocumentRef{teamRef, room, parentRef, relation}
			versions := make([]time.Time, len(docs))
			for i, doc := range docs {
				value, err := doc.Get(ctx)
				if err != nil {
					t.Fatal(err)
				}
				versions[i] = value.UpdateTime
			}
			for _, path := range []string{"/api/v1/groups", "/api/v1/groups/" + roomID} {
				wantStatus := http.StatusOK
				if tc.actor == "" {
					wantStatus = http.StatusUnauthorized
				} else if !tc.want && strings.HasSuffix(path, roomID) {
					wantStatus = http.StatusNotFound
				}
				response := httptest.NewRecorder()
				mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
				if response.Code != wantStatus || strings.Contains(response.Body.String(), roomID) != tc.want {
					t.Fatalf("%s: %d %s", path, response.Code, response.Body)
				}
			}
			for i, doc := range docs {
				value, err := doc.Get(ctx)
				if err != nil || !value.UpdateTime.Equal(versions[i]) {
					t.Fatalf("read changed %s: %v", doc.Path, err)
				}
			}
		})
	}
}
