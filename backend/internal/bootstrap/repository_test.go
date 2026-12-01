package bootstrap

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"cloud.google.com/go/firestore"
	discussionhttp "github.com/963sup/line-mini-app-bot/internal/business/discussion/adapter/http"
	discussiondto "github.com/963sup/line-mini-app-bot/internal/business/discussion/application/dto"
	discussionentity "github.com/963sup/line-mini-app-bot/internal/business/discussion/domain/entity"
	explorehttp "github.com/963sup/line-mini-app-bot/internal/business/explore/adapter/http"
	issuehttp "github.com/963sup/line-mini-app-bot/internal/business/issue/adapter/http"
	issuedto "github.com/963sup/line-mini-app-bot/internal/business/issue/application/dto"
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/domain/entity"
	milestonedomain "github.com/963sup/line-mini-app-bot/internal/business/milestone/domain"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	repohttp "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/http"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	searchrepository "github.com/963sup/line-mini-app-bot/internal/business/search/adapter/repository"
	searchquery "github.com/963sup/line-mini-app-bot/internal/business/search/application/query"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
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
	replayedIssue, err := issues.Create(ctx, actor, local, "create-issue-0001", content)
	if err != nil || replayedIssue.ID != work.ID || replayedIssue.Number != work.Number {
		t.Fatalf("issue replay: %+v, %v", replayedIssue, err)
	}
	if _, err := issues.Create(ctx, actor, local, "create-issue-0001", issueentity.Content{Title: "different"}); !errors.Is(err, issueentity.ErrCreationConflict) {
		t.Fatalf("issue replay with changed content: %v", err)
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

	replayedDiscussion, err := discussions.Create(ctx, actor, local, "create-topic-0001", topic)
	if err != nil || replayedDiscussion.ID != thread.ID {
		t.Fatalf("discussion replay: %+v, %v", replayedDiscussion, err)
	}
	if _, err := discussions.Create(ctx, actor, local, "create-topic-0001", discussionentity.Content{Title: "different"}); !errors.Is(err, discussionentity.ErrCreationConflict) {
		t.Fatalf("discussion replay with changed content: %v", err)
	}
	comment, err := discussions.CreateComment(ctx, actor, local, thread.ID, "create-comment-0001", "original")
	if err != nil {
		t.Fatal(err)
	}
	replayedComment, err := discussions.CreateComment(ctx, actor, local, thread.ID, "create-comment-0001", "original")
	if err != nil || replayedComment.ID != comment.ID {
		t.Fatalf("comment replay: %+v, %v", replayedComment, err)
	}
	if _, err := discussions.CreateComment(ctx, actor, local, thread.ID, "create-comment-0001", "different"); !errors.Is(err, discussionentity.ErrCreationConflict) {
		t.Fatalf("comment replay with changed content: %v", err)
	}
	if _, err := discussions.UpdateComment(ctx, actor, local, thread.ID, comment.ID, "edited", comment.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := discussions.UpdateComment(ctx, actor, local, thread.ID, comment.ID, "stale", comment.Version); !errors.Is(err, discussionentity.ErrConflict) {
		t.Fatalf("stale comment update: %v", err)
	}

	labelService := newLabels(catalog, labels)
	localLabel, err := labelService.Create(ctx, actor, local, "local-label-00001", "before")
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := labelService.Rename(ctx, actor, local, localLabel.ID, "before", "after")
	if err != nil || renamed.ID != localLabel.ID || renamed.Name != "after" {
		t.Fatalf("rename: %+v, %v", renamed, err)
	}
	localIDs := []string{localLabel.ID}
	classifiedIssue, err := issues.Update(ctx, actor, local, work.ID, issueentity.Update{
		Content: content, State: work.State, ExpectedVersion: work.Version, LabelIDs: &localIDs,
	})
	if err != nil || !slices.Equal(classifiedIssue.LabelIDs, localIDs) {
		t.Fatalf("issue with renamed label: %+v, %v", classifiedIssue, err)
	}
	classifiedDiscussion, err := discussions.Update(ctx, actor, local, thread.ID, discussionentity.Update{
		Content: topic, ExpectedVersion: thread.Version, LabelIDs: &localIDs,
	})
	if err != nil || !slices.Equal(classifiedDiscussion.LabelIDs, localIDs) {
		t.Fatalf("discussion with renamed label: %+v, %v", classifiedDiscussion, err)
	}
	if _, err := discussions.Update(ctx, actor, local, thread.ID, discussionentity.Update{
		Content: discussionentity.Content{Title: "stale"}, ExpectedVersion: thread.Version,
	}); !errors.Is(err, discussionentity.ErrConflict) {
		t.Fatalf("stale discussion update: %v", err)
	}

	mux := http.NewServeMux()
	issuehttp.Register(mux, issues, repositoryTestActor(actor))
	discussionhttp.Register(mux, discussions, repositoryTestActor(actor))
	base := "/api/v1/repositories/" + local
	for _, tc := range []struct{ method, path, key, body string }{
		{http.MethodPost, base + "/issues", "create-issue-0001", `{"title":"different","body":""}`},
		{http.MethodPost, base + "/discussions", "create-topic-0001", `{"title":"different","body":""}`},
		{http.MethodPost, base + "/discussions", "create-issue-0001", `{"title":"different","body":""}`},
		{http.MethodPost, base + "/discussions/" + thread.ID + "/comments", "create-comment-0001", `{"body":"different"}`},
		{http.MethodPatch, base + "/discussions/" + thread.ID, "", `{"title":"stale","body":"","expectedVersion":1}`},
		{http.MethodPatch, base + "/discussions/" + thread.ID + "/comments/" + comment.ID, "", `{"body":"stale","expectedVersion":1}`},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		if tc.key != "" {
			req.Header.Set("Idempotency-Key", tc.key)
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != http.StatusConflict {
			t.Fatalf("%s %s status %d, want 409: %s", tc.method, tc.path, res.Code, res.Body)
		}
	}

	for n := range 20 {
		issueKey := fmt.Sprintf("unmatched-issue-%02d", n)
		if _, err := issues.Create(ctx, actor, local, issueKey, issueentity.Content{Title: "unmatched"}); err != nil {
			t.Fatal(err)
		}
		discussionKey := fmt.Sprintf("unmatched-discussion-%02d", n)
		if _, err := discussions.Create(ctx, actor, local, discussionKey, discussionentity.Content{Title: "unmatched"}); err != nil {
			t.Fatal(err)
		}
	}
	issueFilter := issuedto.Filter{Query: content.Title}
	issuePage, err := issues.List(ctx, actor, local, issueFilter)
	if err != nil || len(issuePage.Items) != 0 || issuePage.NextCursor == "" {
		t.Fatalf("filtered issue page: %+v, %v", issuePage, err)
	}
	issueFilter.Cursor = issuePage.NextCursor
	issuePage, err = issues.List(ctx, actor, local, issueFilter)
	if err != nil || len(issuePage.Items) != 1 || issuePage.Items[0].ID != work.ID {
		t.Fatalf("continued issue page: %+v, %v", issuePage, err)
	}
	if _, err := issues.List(ctx, actor, other, issueFilter); !errors.Is(err, issueentity.ErrInput) {
		t.Fatalf("issue cursor from another repository: %v", err)
	}
	issueFilter.Query = "unmatched"
	if _, err := issues.List(ctx, actor, local, issueFilter); !errors.Is(err, issueentity.ErrInput) {
		t.Fatalf("issue cursor from another query: %v", err)
	}

	discussionFilter := discussiondto.Filter{Query: topic.Title}
	discussionPage, err := discussions.List(ctx, actor, local, discussionFilter)
	if err != nil || len(discussionPage.Items) != 0 || discussionPage.NextCursor == "" {
		t.Fatalf("filtered discussion page: %+v, %v", discussionPage, err)
	}
	discussionFilter.Cursor = discussionPage.NextCursor
	discussionPage, err = discussions.List(ctx, actor, local, discussionFilter)
	if err != nil || len(discussionPage.Items) != 1 || discussionPage.Items[0].ID != thread.ID {
		t.Fatalf("continued discussion page: %+v, %v", discussionPage, err)
	}
}

type repositoryTestActor string

func (actor repositoryTestActor) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	return string(actor), "", true
}

func TestExploreDiscoveryDoesNotGrantRepositoryAccess(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-explore-access")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	root := db.Collection("channels").NewDoc()
	store := &repodb.Store{Client: db, ChannelID: root.ID}
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const reader = repositoryTestActor("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	visible, private, inactive := strings.Repeat("1", 32), strings.Repeat("2", 32), strings.Repeat("3", 32)
	for _, id := range []string{visible, private, inactive} {
		if err := store.CreateRepository(ctx, owner, id, "alpha", "USER", owner); err != nil {
			t.Fatal(err)
		}
	}
	repositories := root.Collection("repositories")
	if _, err := repositories.Doc(visible).Update(ctx, []firestore.Update{{Path: "discoverable", Value: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := repositories.Doc(inactive).Update(ctx, []firestore.Update{
		{Path: "discoverable", Value: true}, {Path: "status", Value: "INACTIVE"},
	}); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	explorehttp.Register(mux, searchquery.Service{Repositories: searchrepository.Source{Discovery: repoapp.Discovery{Store: store}}}, reader)
	repohttp.Register(mux, &repoapp.Service{Store: store}, reader)
	results := httptest.NewRecorder()
	mux.ServeHTTP(results, httptest.NewRequest(http.MethodGet, "/api/v1/explore?type=repository&q=alpha", nil))
	var page publicapi.ExplorePage
	if err := json.Unmarshal(results.Body.Bytes(), &page); err != nil || results.Code != http.StatusOK || len(page.Items) != 1 || page.Items[0].Id != visible {
		t.Fatalf("discovery status %d: %s (%v)", results.Code, results.Body, err)
	}
	detail := httptest.NewRecorder()
	mux.ServeHTTP(detail, httptest.NewRequest(http.MethodGet, "/api/v1/repositories/"+visible, nil))
	if detail.Code != http.StatusNotFound {
		t.Fatalf("discovered repository detail status = %d, want 404: %s", detail.Code, detail.Body)
	}
}
