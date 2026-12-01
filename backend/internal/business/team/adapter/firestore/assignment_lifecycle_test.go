package teamdb

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	enterprisedb "github.com/963sup/line-mini-app-bot/internal/business/enterprise/adapter/firestore"
	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/dto"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/firestore"

	"cloud.google.com/go/firestore"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	teamapp "github.com/963sup/line-mini-app-bot/internal/business/team/application"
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
	memberships := membershipdb.Store{DB: db, Channel: root.ID, OrganizationScope: orgdb.MembershipScope, OwnerRevision: orgdb.OwnerRevision, EnterpriseScope: enterprisedb.MembershipScope, TeamParent: MembershipParent}
	store := Store{OrganizationScope: orgdb.ResourceScope, EnterpriseScope: enterprisedb.ResourceScope, DB: db, Channel: root.ID, EnterpriseRole: memberships.EnterpriseRole, TeamMember: memberships.TeamMember}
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
