package firestore_test

import (
	"errors"
	"net"
	"os"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	issuedb "github.com/963sup/line-mini-app-bot/internal/business/issue/adapter/firestore"
	milestonedb "github.com/963sup/line-mini-app-bot/internal/business/milestone/adapter/firestore"
	milestoneapp "github.com/963sup/line-mini-app-bot/internal/business/milestone/application"
	milestonedomain "github.com/963sup/line-mini-app-bot/internal/business/milestone/domain"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
)

func TestRepositoryMilestoneLifecycle(t *testing.T) {
	endpoint := os.Getenv("FIRESTORE_EMULATOR_HOST")
	if endpoint == "" {
		t.Skip("requires Firestore emulator")
	}
	host, _, err := net.SplitHostPort(endpoint)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		t.Fatal("requires loopback emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "milestone-local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	channel := client.Collection("channels").NewDoc()
	repos := repodb.Store{Client: client, ChannelID: channel.ID}
	storage := milestonedb.Store{Client: client, ChannelID: channel.ID, AllowsRepository: repos.AllowsRepository, CountIssues: issuedb.CountRepositoryIssues}
	service := milestoneapp.Service{Repositories: &repoapp.Service{Store: &repos}, Store: &storage}
	actor := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	rid, other := strings.Repeat("1", 32), strings.Repeat("2", 32)
	for _, id := range []string{rid, other} {
		_, err := channel.Collection("repositories").Doc(id).Create(ctx, map[string]any{"id": id, "ownerType": "USER", "ownerId": actor, "version": int64(1), "status": "ACTIVE"})
		if err != nil {
			t.Fatal(err)
		}
	}
	content := milestonedomain.Content{Title: "Delivery", DueDate: "2027-01-15"}
	const key = "create-milestone-001"
	created, err := service.Create(ctx, actor, rid, key, content)
	if err != nil || created.Version != 1 || created.IssueCount != 0 || created.RepositoryID != rid {
		t.Fatalf("create: %+v, %v", created, err)
	}
	replay, err := service.Create(ctx, actor, rid, key, content)
	if err != nil || replay.ID != created.ID {
		t.Fatalf("replay: %+v, %v", replay, err)
	}
	if _, err := service.Get(ctx, actor, other, created.ID); !errors.Is(err, milestonedomain.ErrNotFound) {
		t.Fatalf("other repository: %v", err)
	}
	changes := milestonedomain.Update{Content: content, ExpectedVersion: 1, State: "completed"}
	updated, err := service.Update(ctx, actor, rid, created.ID, changes)
	if err != nil || updated.Version != 2 || updated.State != "completed" || updated.DueDate != content.DueDate {
		t.Fatalf("update: %+v, %v", updated, err)
	}
	if _, err := service.Update(ctx, actor, rid, created.ID, changes); !errors.Is(err, milestonedomain.ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}

	concurrent := milestonedomain.Update{Content: content, ExpectedVersion: updated.Version, State: "open"}
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := service.Update(ctx, actor, rid, created.ID, concurrent)
			results <- err
		}()
	}
	var successes, conflicts int
	for range 2 {
		switch err := <-results; {
		case err == nil:
			successes++
		case errors.Is(err, milestonedomain.ErrConflict):
			conflicts++
		default:
			t.Fatalf("concurrent update: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent updates: %d successes, %d conflicts", successes, conflicts)
	}
	stored, err := service.Get(ctx, actor, rid, created.ID)
	if err != nil || stored.Version != updated.Version+1 || stored.State != "open" {
		t.Fatalf("after concurrent reopen: %+v, %v", stored, err)
	}

	repo := channel.Collection("repositories").Doc(rid)
	if _, err := repo.Update(ctx, []firestore.Update{{Path: "ownerId", Value: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}); err != nil {
		t.Fatal(err)
	}
	changes.ExpectedVersion = stored.Version
	if _, err := service.Update(ctx, actor, rid, created.ID, changes); !errors.Is(err, milestonedomain.ErrNotFound) {
		t.Fatalf("update after losing repository eligibility: %v", err)
	}
}
