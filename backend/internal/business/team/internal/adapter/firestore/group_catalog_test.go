package teamdb

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"

	"cloud.google.com/go/firestore"
	teamentity "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/entity"
	teamevent "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/event"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGroupCatalogUsesFormalTeamQualification(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := firestore.NewClient(ctx, "team-catalog-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	root := client.Collection("channels").NewDoc()
	id := "C" + strings.Repeat("a", 32)
	teamID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	team := root.Collection("teams").Doc(teamID)
	if _, err := root.Collection("teamLineGroups").Doc(id).Set(ctx, map[string]any{"teamId": teamID}); err != nil {
		t.Fatal(err)
	}
	candidate := root.Collection("memberships").Doc(firestorekey.Encode("team", teamID, "actor"))
	defer func() { _, _ = team.Delete(context.Background()) }()
	defer func() { _, _ = candidate.Delete(context.Background()) }()
	if _, err := candidate.Set(ctx, map[string]any{"userId": "actor", "resourceType": "team", "resourceId": teamID}); err != nil {
		t.Fatal(err)
	}
	if _, err := team.Set(ctx, map[string]any{"groupId": id, "name": "Team", "status": "ACTIVE"}); err != nil {
		t.Fatal(err)
	}
	allowed := true
	catalog := GroupCatalog{Candidates: membershipdb.TeamCandidates, Store: Store{DB: client, Channel: root.ID, TeamMember: func(*firestore.Transaction, *firestore.DocumentRef, string, string, string, string) (bool, error) {
		return allowed, nil
	}}}
	page, err := catalog.List(ctx, "actor", "")
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != id || page.Items[0].Name != "Team" {
		t.Fatalf("formal team missing: %+v %v", page, err)
	}
	detail, err := catalog.Get(ctx, "actor", id)
	if err != nil || detail.GroupID != id || detail.ID != id {
		t.Fatalf("external chat lookup: %+v %v", detail, err)
	}
	if _, err := catalog.Get(ctx, "actor", teamID); !errors.Is(err, teamentity.ErrNotFound) {
		t.Fatalf("team UUID accepted as LINE chat: %v", err)
	}
	allowed = false
	page, err = catalog.List(ctx, "actor", "")
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("candidate bypassed formal membership: %+v %v", page, err)
	}
	if _, err := catalog.Get(ctx, "actor", id); !errors.Is(err, teamentity.ErrNotFound) {
		t.Fatalf("detail did not deny revoked membership: %v", err)
	}
}

func TestLINEObservationWritesOnlyRoomAndRejectsOlderEvents(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires FIRESTORE_EMULATOR_HOST")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := firestore.NewClient(ctx, "team-observation-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	root := client.Collection("channels").NewDoc()
	id := "C" + strings.Repeat("a", 32)
	store := LINEObservation{Store: Store{DB: client, Channel: root.ID}}
	ref := root.Collection("teamLineGroups").Doc(id)
	defer func() { _, _ = ref.Delete(context.Background()) }()
	at := time.Now().UTC().Truncate(time.Millisecond)
	_, err = ref.Set(ctx, map[string]any{"lineEventId": "first-leave", "lineEventAt": at, "lineDisconnected": true})
	if err != nil {
		t.Fatal(err)
	}
	stale := teamevent.Observation{GroupID: id, Status: "ACTIVE", EventID: "old-redelivery", At: at.Add(-time.Second)}
	if err := store.Observe(ctx, stale); err != nil {
		t.Fatal(err)
	}
	before, err := ref.Get(ctx)
	if err != nil || before.Data()["lineDisconnected"] != true || before.Data()["lineEventId"] != "first-leave" {
		t.Fatalf("delayed event changed the room watermark: %v %v", before, err)
	}
	at = at.Add(time.Second)
	event := teamevent.Observation{GroupID: id, Status: "ACTIVE", EventID: "join", Name: "Team", At: at, Users: []string{"actor"}}
	if err := store.Observe(ctx, event); err != nil {
		t.Fatal(err)
	}
	if accepted, err := ref.Get(ctx); err != nil || accepted.Data()["lineEventId"] != "join" || accepted.Data()["status"] != nil || accepted.Data()["lineDisconnected"] != false {
		t.Fatalf("fresh event did not establish its watermark: %v %v", accepted, err)
	}
	leave := event
	leave.EventID, leave.Status, leave.At = "leave", "INACTIVE", at.Add(time.Second)
	if err := store.Observe(ctx, leave); err != nil {
		t.Fatal(err)
	}
	if err := store.Observe(ctx, event); err != nil {
		t.Fatal(err)
	}
	team, err := ref.Get(ctx)
	if err != nil || team.Data()["lineDisconnected"] != true {
		t.Fatalf("observation changed accepted state or ownership: %v %v", team, err)
	}
	if _, err := root.Collection("groups").Doc(id).Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatalf("old group document was written: %v", err)
	}
}

func TestCatalogContinuesPastOtherMemberships(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "group-page-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := client.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	root := client.Collection("channels").NewDoc()
	id := "C" + strings.Repeat("4", 32)
	teamID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	err = client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := tx.Set(root.Collection("teamLineGroups").Doc(id), map[string]any{"teamId": teamID}); err != nil {
			return err
		}
		for _, key := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
			if err := tx.Set(root.Collection("memberships").Doc("0"+key), map[string]any{"userId": "reader", "resourceType": "organization"}); err != nil {
				return err
			}
		}
		if err := tx.Set(root.Collection("memberships").Doc(firestorekey.Encode("team", teamID, "reader")), map[string]any{"userId": "reader", "resourceType": "team", "resourceId": teamID}); err != nil {
			return err
		}
		if err := tx.Set(root.Collection("teams").Doc(teamID), map[string]any{"groupId": id, "name": "Team", "status": "ACTIVE"}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	catalog := GroupCatalog{Candidates: membershipdb.TeamCandidates, Store: Store{DB: client, Channel: root.ID, TeamMember: func(*firestore.Transaction, *firestore.DocumentRef, string, string, string, string) (bool, error) {
		return true, nil
	}}}
	first, err := catalog.List(ctx, "reader", "")
	if err != nil || len(first.Items) != 0 || first.NextCursor == "" {
		t.Fatal(first, err)
	}
	last, err := catalog.List(ctx, "reader", first.NextCursor)
	if err != nil || len(last.Items) != 1 || last.Items[0].ID != id || last.NextCursor != "" {
		t.Fatal(last, err)
	}
}
