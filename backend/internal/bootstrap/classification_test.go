package bootstrap

import (
	"errors"
	"os"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	discussionentity "github.com/963sup/line-mini-app-bot/internal/business/discussion/domain/entity"
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/domain/entity"
	milestonedomain "github.com/963sup/line-mini-app-bot/internal/business/milestone/domain"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
)

// Exercise the composed validators with real source documents in a different repository.
func TestCrossRepositoryClassification(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-content-scope")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	root := client.Collection("channels").NewDoc()
	actor := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	local, other := strings.Repeat("1", 32), strings.Repeat("2", 32)
	repos := &repodb.Store{Client: client, ChannelID: root.ID}
	catalog := &repoapp.Service{Store: repos}
	for _, id := range []string{local, other} {
		if err := repos.CreateRepository(ctx, actor, id, "test", "USER", actor); err != nil {
			t.Fatal(err)
		}
	}
	labels, goals, _ := newRepositoryContentStores(repos)
	label, err := newLabels(catalog, labels).Create(ctx, actor, other, "create-label-0001", "urgent")
	if err != nil {
		t.Fatal(err)
	}
	goal, err := newMilestones(catalog, goals).Create(ctx, actor, other, "create-goal-00001", milestonedomain.Content{Title: "delivery"})
	if err != nil {
		t.Fatal(err)
	}
	issues := newIssues(labels, goals, catalog, repos)
	content := issueentity.Content{Title: "inspection"}
	work, err := issues.Create(ctx, actor, local, "create-issue-0001", content)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{label.ID}
	for _, in := range []issueentity.Update{
		{Content: content, State: work.State, ExpectedVersion: work.Version, LabelIDs: &ids},
		{Content: content, State: work.State, ExpectedVersion: work.Version, MilestoneID: &goal.ID},
	} {
		if _, err := issues.Update(ctx, actor, local, work.ID, in); !errors.Is(err, issueentity.ErrInput) {
			t.Fatalf("invalid issue classification: %v", err)
		}
	}
	persisted, err := issues.Get(ctx, actor, local, work.ID)
	if err != nil || persisted.Version != work.Version || len(persisted.LabelIDs) != 0 || persisted.MilestoneID != "" {
		t.Fatalf("issue after rejection: %+v, %v", persisted, err)
	}
	discussions := newDiscussions(labels, catalog, repos)
	topic := discussionentity.Content{Title: "proposal"}
	thread, err := discussions.Create(ctx, actor, local, "create-topic-0001", topic)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := discussions.Update(ctx, actor, local, thread.ID, discussionentity.Update{Content: topic, ExpectedVersion: thread.Version, LabelIDs: &ids}); !errors.Is(err, discussionentity.ErrInput) {
		t.Fatalf("invalid discussion classification: %v", err)
	}
	current, err := discussions.Get(ctx, actor, local, thread.ID)
	if err != nil || current.Version != thread.Version || len(current.LabelIDs) != 0 {
		t.Fatalf("discussion after rejection: %+v, %v", current, err)
	}
}
