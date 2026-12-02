package teamdb

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/team"
	"os"
	"strings"
	"testing"
	"time"

	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/composition"
	enterprisecomposition "github.com/963sup/line-mini-app-bot/internal/business/enterprise/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"cloud.google.com/go/firestore"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	teamapp "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application"
	teamdomain "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain"
	teamevent "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/event"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

func TestObservedTeamCanOpenWithLINEAndParentAuthority(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	db, err := firestore.NewClient(ctx, "team-activation-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	root := db.Collection("channels").NewDoc()
	teamID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	groupID := "C" + strings.Repeat("a", 32)
	actor := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	parent := "a5b7ccea-49f7-4b64-b255-9a79ad22b81f"
	lineMember := false
	readers := membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope, EnterpriseScope: enterprisecomposition.MembershipScope, TeamParent: MembershipParent}
	qualification := membershipdb.New(db, root.ID, readers)
	owners := orgcomposition.New(db, root.ID, orgcomposition.Dependencies{OrganizationMember: qualification.OrganizationMember})
	readers.EffectiveOwners = owners.EffectiveOwners
	memberships := membershipdb.New(db, root.ID, readers)
	store := Store{
		OrganizationScope: orgcomposition.ResourceScope, EnterpriseScope: enterprisecomposition.ResourceScope, DirectNomination: authorizationdb.DirectNomination, ConsumeBinding: authorizationdb.ConsumeBinding,
		DB: db, Channel: root.ID, OpenMembership: memberships.OpenTeamMembership, RequireParentManager: memberships.RequireTeamParentManager, TeamMember: memberships.TeamMember,
	}
	cmd := teamdomain.Activation{Actor: actor, TeamID: teamID, GroupID: groupID, Scope: "enterprise", ManagementID: parent, Maintainer: actor}
	check := func(_ context.Context, group, user string) (bool, error) {
		return lineMember && group == groupID && user == actor, nil
	}
	joined := time.Now()
	observer := LINEObservation{Store: store}
	if err := observer.Observe(ctx, teamevent.Observation{GroupID: groupID, Status: "ACTIVE", EventID: "join", At: joined}); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = root.Collection("teams").Doc(teamID).Delete(context.Background()) }()
	enterprise := root.Collection("enterprises").Doc(parent)
	if _, err := enterprise.Set(ctx, map[string]any{"name": "Enterprise"}); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = enterprise.Delete(context.Background()) }()
	qual := root.Collection("memberships").Doc(firestorekey.Encode("enterprise", parent, actor))
	if _, err := qual.Set(ctx, map[string]any{"status": "active", "role": "owner", "generation": 1, "version": 1}); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = qual.Delete(context.Background()) }()
	if err := teamapp.Activate(ctx, store, check, cmd); !errors.Is(err, teamdomain.ErrActivationDenied) {
		t.Fatalf("actor outside LINE group could open Team: %v", err)
	}
	teamRef := root.Collection("teams").Doc(teamID)
	if _, err := teamRef.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatalf("LINE event created a business team: %v", err)
	}
	standalone := cmd
	standalone.GroupID = ""
	standalone.TeamID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	if err := teamapp.Activate(ctx, store, nil, standalone); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.IsTeamMember(ctx, standalone.TeamID, actor); err != nil || !ok {
		t.Fatalf("standalone membership: %v %v", ok, err)
	}
	lineMember = true
	if err := teamapp.Activate(ctx, store, check, cmd); !errors.Is(err, teamdomain.ErrActivationDenied) {
		t.Fatalf("ordinary member linked group: %v", err)
	}
	if _, err := root.Collection("lineGroupSetupOperators").Doc(groupID).Set(ctx, map[string]any{"userId": actor}); err != nil {
		t.Fatal(err)
	}
	leaveDuringLookup := func(ctx context.Context, _, _ string) (bool, error) {
		return true, observer.Observe(ctx, teamevent.Observation{GroupID: groupID, EventID: "leave-during-opening", Status: "INACTIVE", At: joined.Add(time.Millisecond)})
	}
	if err := teamapp.Activate(ctx, store, leaveDuringLookup, cmd); !errors.Is(err, teamdomain.ErrActivationDenied) {
		t.Fatalf("disconnected before commit: %v", err)
	}
	if err := observer.Observe(ctx, teamevent.Observation{GroupID: groupID, EventID: "join-again", Status: "ACTIVE", At: joined.Add(2 * time.Millisecond)}); err != nil {
		t.Fatal(err)
	}
	lineMember = true
	if err := teamapp.Activate(ctx, store, check, cmd); err != nil {
		t.Fatalf("qualified actor could not open observed Team: %v", err)
	}
	defer func() {
		_, _ = root.Collection("memberships").Doc(firestorekey.Encode("team", teamID, actor)).Delete(context.Background())
	}()
	defer func() {
		_, _ = root.Collection("membershipAudits").Doc(firestorekey.Encode("team_opened", teamID)).Delete(context.Background())
	}()
	if _, err := teamRef.Update(ctx, []firestore.Update{{Path: "disabled", Value: true}}); err != nil {
		t.Fatal(err)
	}
	if err := teamapp.Activate(ctx, store, check, cmd); !errors.Is(err, teamdomain.ErrActivationDenied) {
		t.Fatal("disabled team replay", err)
	}
	if _, err := teamRef.Update(ctx, []firestore.Update{{Path: "disabled", Value: false}}); err != nil {
		t.Fatal(err)
	}
	duplicate := cmd
	duplicate.TeamID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	if err := teamapp.Activate(ctx, store, check, duplicate); !errors.Is(err, teamdomain.ErrActivationConflict) {
		t.Fatal("room claimed twice", err)
	}
	wrongRoom := cmd
	wrongRoom.GroupID = "C" + strings.Repeat("b", 32)
	if err := teamapp.Activate(ctx, store, check, wrongRoom); !errors.Is(err, teamdomain.ErrActivationConflict) {
		t.Fatal("existing team rebound to a different room", err)
	}
	lineMember = false
	if err := teamapp.Activate(ctx, store, nil, cmd); err != nil {
		t.Fatalf("exact replay required LINE: %v", err)
	}
	if ok, err := store.IsTeamMember(ctx, teamID, actor); err != nil || !ok {
		t.Fatalf("formal qualification missing: %v %v", ok, err)
	}
	target := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	targetParent := root.Collection("memberships").Doc(firestorekey.Encode("enterprise", parent, target))
	if _, err := targetParent.Set(ctx, map[string]any{"role": "member", "status": "active", "version": 1, "generation": 1}); err != nil {
		t.Fatal(err)
	}
	change := membershipdb.TeamMemberChange{ActorID: actor, TargetID: target, TeamID: teamID, Role: "member", RequestID: "grant"}
	// Simultaneous delivery of the same command must produce one relationship version.
	errs := make(chan error, 2)
	for range 2 {
		go func() { errs <- memberships.ChangeTeamMember(ctx, change, team.CanManageMember) }()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	checkAccess := func(want bool) {
		t.Helper()
		got, err := store.IsTeamMember(ctx, teamID, target)
		if err != nil || got != want {
			t.Fatalf("access=%v want=%v err=%v", got, want, err)
		}
	}
	catalog := GroupCatalog{Store: store, Candidates: membershipdb.TeamCandidates}
	checkMenu := func(user string, visible bool) {
		t.Helper()
		page, err := catalog.List(ctx, user, "")
		if err != nil || visible && (len(page.Items) != 1 || page.Items[0].GroupID != groupID) || !visible && len(page.Items) != 0 {
			t.Fatalf("group menu for %s: %+v, %v", user, page, err)
		}
	}
	at := time.Now().Add(time.Second)
	observe := func(id, status, name string, when time.Time) {
		t.Helper()
		if err := observer.Observe(ctx, teamevent.Observation{GroupID: groupID, EventID: id, Status: status, Name: name, At: when}); err != nil {
			t.Fatal(err)
		}
	}
	checkMenu(target, true)
	observe("leave", "INACTIVE", "", at)
	checkAccess(true)
	checkMenu(target, false)
	replay := cmd
	replay.GroupID = ""
	if err := teamapp.Activate(ctx, store, nil, replay); err != nil {
		t.Fatal("offline activation replay", err)
	}
	observe("stale", "ACTIVE", "Stale", at)
	checkMenu(actor, false)
	checkAccess(true)
	if _, err := targetParent.Update(ctx, []firestore.Update{{Path: "status", Value: "removed"}, {Path: "version", Value: 2}}); err != nil {
		t.Fatal(err)
	}
	checkAccess(false)
	observe("rejoin", "ACTIVE", "Renamed room", at.Add(time.Second))
	checkAccess(false)
	checkMenu(target, false)
	checkMenu(actor, true)
	if _, err := targetParent.Update(ctx, []firestore.Update{{Path: "status", Value: "active"}, {Path: "generation", Value: 2}, {Path: "version", Value: 3}}); err != nil {
		t.Fatal(err)
	}
	checkAccess(false)
	if err := memberships.ChangeTeamMember(ctx, change, team.CanManageMember); err != nil {
		t.Fatal(err)
	}
	checkAccess(false)
	change.RequestID = "regrant"
	change.ExpectedVersion = 1
	if err := memberships.ChangeTeamMember(ctx, change, team.CanManageMember); err != nil {
		t.Fatal(err)
	}
	checkAccess(true)
	observe("leave-again", "INACTIVE", "", at.Add(2*time.Second))
	change.RequestID, change.Role, change.ExpectedVersion = "remove", "", 2
	if err := memberships.ChangeTeamMember(ctx, change, team.CanManageMember); err != nil {
		t.Fatal(err)
	}
	observe("return", "ACTIVE", "New room name", at.Add(3*time.Second))
	checkAccess(false)
	checkMenu(target, false)
	checkMenu(actor, true)
	change.RequestID, change.Role, change.ExpectedVersion = "grant-again", "member", 3
	if err := memberships.ChangeTeamMember(ctx, change, team.CanManageMember); err != nil {
		t.Fatal(err)
	}
	checkAccess(true)
	if _, err := teamRef.Update(ctx, []firestore.Update{{Path: "managementId", Value: "66596fe8-abf0-4a55-8799-89d60b3cafbd"}}); err != nil {
		t.Fatal(err)
	}
	checkAccess(false)
}
