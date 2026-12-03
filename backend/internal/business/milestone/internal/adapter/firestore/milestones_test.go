package firestore_test

import (
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	issuecomposition "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/milestone"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	"net"
	"os"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"

	milestonedb "github.com/963sup/line-mini-app-bot/internal/business/milestone/internal/adapter/firestore"
	milestoneapp "github.com/963sup/line-mini-app-bot/internal/business/milestone/internal/application"
	milestonedomain "github.com/963sup/line-mini-app-bot/internal/business/milestone/internal/domain"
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
	repos := repocomposition.New(client, channel.ID, repocomposition.Dependencies{})
	storage := milestonedb.Store{Client: client, ChannelID: channel.ID, AllowsRepository: repos.AllowsRepository, CountIssues: issuecomposition.MilestoneIssueCounts}
	service := milestoneapp.Service{Repositories: repos, Store: &storage}
	actor := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	rid, other := strings.Repeat("1", 32), strings.Repeat("2", 32)
	for _, id := range []string{rid, other} {
		_, err := channel.Collection("repositories").Doc(id).Create(ctx, map[string]any{"id": id, "slug": "fixture-" + id, "visibility": "private", "ownerType": "USER", "ownerId": actor, "version": int64(1), "status": "ACTIVE"})
		if err != nil {
			t.Fatal(err)
		}
	}
	content := milestone.Content{Title: "Delivery", DueDate: "2027-01-15"}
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
	changes := milestone.Update{Content: content, ExpectedVersion: 1, State: "completed"}
	updated, err := service.Update(ctx, actor, rid, created.ID, changes)
	if err != nil || updated.Version != 2 || updated.State != "completed" || updated.DueDate != content.DueDate {
		t.Fatalf("update: %+v, %v", updated, err)
	}
	if _, err := service.Update(ctx, actor, rid, created.ID, changes); !errors.Is(err, milestonedomain.ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}

	concurrent := milestone.Update{Content: content, ExpectedVersion: updated.Version, State: "open"}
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

	issues := issuecomposition.New(client, channel.ID, issuecomposition.Dependencies{
		ResolveScope: repos.ContentScope, AllowsRepository: repos.AllowsRepository,
		Numbering: repos, Milestones: &storage,
	})
	var closed issue.Issue
	for _, state := range []string{"open", "completed"} {
		content := issue.Content{Title: state + " delivery item"}
		item, err := issues.Create(ctx, actor, rid, "milestone-progress-"+state, content)
		if err != nil {
			t.Fatal(err)
		}
		item, err = issues.Update(ctx, actor, rid, item.ID, issue.Update{
			Content: content, ExpectedVersion: item.Version, State: state, MilestoneID: &created.ID,
		})
		if err != nil {
			t.Fatal(err)
		}
		if state == "completed" {
			closed = item
		}
	}
	assertProgress := func(total, completed int64) {
		t.Helper()
		goal, err := service.Get(ctx, actor, rid, created.ID)
		if err != nil || goal.IssueCount != total || goal.CompletedIssueCount != completed || goal.State != "open" || goal.Version != stored.Version {
			t.Fatalf("progress (%d/%d): %+v, %v", completed, total, goal, err)
		}
	}
	assertProgress(2, 1)
	unassigned := ""
	if _, err := issues.Update(ctx, actor, rid, closed.ID, issue.Update{
		Content: issue.Content{Title: closed.Title}, ExpectedVersion: closed.Version,
		State: closed.State, MilestoneID: &unassigned,
	}); err != nil {
		t.Fatal(err)
	}
	assertProgress(1, 0)

	repo := channel.Collection("repositories").Doc(rid)
	if _, err := repo.Update(ctx, []firestore.Update{{Path: "ownerId", Value: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}); err != nil {
		t.Fatal(err)
	}
	changes.ExpectedVersion = stored.Version
	if _, err := service.Update(ctx, actor, rid, created.ID, changes); !errors.Is(err, milestonedomain.ErrNotFound) {
		t.Fatalf("update after losing repository eligibility: %v", err)
	}
}
