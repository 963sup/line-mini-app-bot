package bootstrap

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/discussion"
	discussioncomposition "github.com/963sup/line-mini-app-bot/internal/business/discussion/composition"
	issuecontract "github.com/963sup/line-mini-app-bot/internal/business/issue"
	issuecomposition "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
	objectcontract "github.com/963sup/line-mini-app-bot/internal/business/object"
	objectcomposition "github.com/963sup/line-mini-app-bot/internal/business/object/composition"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	browser "github.com/963sup/line-mini-app-bot/internal/transport/http/browser"

	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"

	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"

	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	explorecomposition "github.com/963sup/line-mini-app-bot/internal/business/explore/composition"

	labelcomposition "github.com/963sup/line-mini-app-bot/internal/business/label/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/milestone"
	milestonecomposition "github.com/963sup/line-mini-app-bot/internal/business/milestone/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"

	searchcomposition "github.com/963sup/line-mini-app-bot/internal/business/search/composition"

	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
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
	repos := newRepositoryRuntime(client, root.ID, repocomposition.Dependencies{})
	for _, id := range []string{local, other} {
		if err := repos.CreateRepository(ctx, actor, id, "test", "USER", actor, "fixture-"+id); err != nil {
			t.Fatal(err)
		}
	}
	labels, goals := newRepositoryContentStores(repos)
	label, err := labels.Create(ctx, actor, other, "create-label-0001", "urgent")
	if err != nil {
		t.Fatal(err)
	}
	goal, err := goals.Create(ctx, actor, other, "create-goal-00001", milestone.Content{Title: "delivery"})
	if err != nil {
		t.Fatal(err)
	}
	issues := newIssues(labels, goals, repos)
	content := issuecontract.Content{Title: "inspection"}
	work, err := issues.Create(ctx, actor, local, "create-issue-0001", content)
	if err != nil {
		t.Fatal(err)
	}
	replayedIssue, err := issues.Create(ctx, actor, local, "create-issue-0001", content)
	if err != nil || replayedIssue.ID != work.ID || replayedIssue.Number != work.Number {
		t.Fatalf("issue replay: %+v, %v", replayedIssue, err)
	}
	if _, err := issues.Create(ctx, actor, local, "create-issue-0001", issuecontract.Content{Title: "different"}); !errors.Is(err, issuecontract.ErrCreationConflict) {
		t.Fatalf("issue replay with changed content: %v", err)
	}

	ids := []string{label.ID}
	for _, in := range []issuecontract.Update{
		{Content: content, State: work.State, ExpectedVersion: work.Version, LabelIDs: &ids},
		{Content: content, State: work.State, ExpectedVersion: work.Version, MilestoneID: &goal.ID},
	} {
		if _, err := issues.Update(ctx, actor, local, work.ID, in); !errors.Is(err, issuecontract.ErrInput) {
			t.Fatalf("invalid issue classification: %v", err)
		}
	}
	persisted, err := issues.Get(ctx, actor, local, work.ID)
	if err != nil || persisted.Version != work.Version || len(persisted.LabelIDs) != 0 || persisted.MilestoneID != "" {
		t.Fatalf("issue after rejection: %+v, %v", persisted, err)
	}
	discussions := newDiscussions(labels, repos)
	topic := discussion.Content{Title: "proposal"}
	thread, err := discussions.Create(ctx, actor, local, "create-topic-0001", topic)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := discussions.Update(ctx, actor, local, thread.ID, discussion.Update{Content: topic, ExpectedVersion: thread.Version, LabelIDs: &ids}); !errors.Is(err, discussion.ErrInput) {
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
	if _, err := discussions.Create(ctx, actor, local, "create-topic-0001", discussion.Content{Title: "different"}); !errors.Is(err, discussion.ErrCreationConflict) {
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
	if _, err := discussions.CreateComment(ctx, actor, local, thread.ID, "create-comment-0001", "different"); !errors.Is(err, discussion.ErrCreationConflict) {
		t.Fatalf("comment replay with changed content: %v", err)
	}
	if _, err := discussions.UpdateComment(ctx, actor, local, thread.ID, comment.ID, "edited", comment.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := discussions.UpdateComment(ctx, actor, local, thread.ID, comment.ID, "stale", comment.Version); !errors.Is(err, discussion.ErrConflict) {
		t.Fatalf("stale comment update: %v", err)
	}
	localLabel, err := labels.Create(ctx, actor, local, "local-label-00001", "before")
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := labels.Rename(ctx, actor, local, localLabel.ID, "before", "after")
	if err != nil || renamed.ID != localLabel.ID || renamed.Name != "after" {
		t.Fatalf("rename: %+v, %v", renamed, err)
	}
	localIDs := []string{localLabel.ID}
	classifiedIssue, err := issues.Update(ctx, actor, local, work.ID, issuecontract.Update{
		Content: content, State: work.State, ExpectedVersion: work.Version, LabelIDs: &localIDs,
	})
	if err != nil || !slices.Equal(classifiedIssue.LabelIDs, localIDs) {
		t.Fatalf("issue with renamed label: %+v, %v", classifiedIssue, err)
	}
	classifiedDiscussion, err := discussions.Update(ctx, actor, local, thread.ID, discussion.Update{
		Content: topic, ExpectedVersion: thread.Version, LabelIDs: &localIDs,
	})
	if err != nil || !slices.Equal(classifiedDiscussion.LabelIDs, localIDs) {
		t.Fatalf("discussion with renamed label: %+v, %v", classifiedDiscussion, err)
	}
	if _, err := discussions.Update(ctx, actor, local, thread.ID, discussion.Update{
		Content: discussion.Content{Title: "stale"}, ExpectedVersion: thread.Version,
	}); !errors.Is(err, discussion.ErrConflict) {
		t.Fatalf("stale discussion update: %v", err)
	}

	mux := http.NewServeMux()
	issuecomposition.Register(mux, issues, repositoryTestActor(actor))
	discussioncomposition.Register(mux, discussions, repositoryTestActor(actor))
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
		if _, err := issues.Create(ctx, actor, local, issueKey, issuecontract.Content{Title: "unmatched"}); err != nil {
			t.Fatal(err)
		}
		discussionKey := fmt.Sprintf("unmatched-discussion-%02d", n)
		if _, err := discussions.Create(ctx, actor, local, discussionKey, discussion.Content{Title: "unmatched"}); err != nil {
			t.Fatal(err)
		}
	}
	issueFilter := issuecontract.Filter{Query: content.Title}
	issuePage, err := issues.List(ctx, actor, local, issueFilter)
	if err != nil || len(issuePage.Items) != 0 || issuePage.NextCursor == "" {
		t.Fatalf("filtered issue page: %+v, %v", issuePage, err)
	}
	issueFilter.Cursor = issuePage.NextCursor
	issuePage, err = issues.List(ctx, actor, local, issueFilter)
	if err != nil || len(issuePage.Items) != 1 || issuePage.Items[0].ID != work.ID {
		t.Fatalf("continued issue page: %+v, %v", issuePage, err)
	}
	if _, err := issues.List(ctx, actor, other, issueFilter); !errors.Is(err, issuecontract.ErrInput) {
		t.Fatalf("issue cursor from another repository: %v", err)
	}
	issueFilter.Query = "unmatched"
	if _, err := issues.List(ctx, actor, local, issueFilter); !errors.Is(err, issuecontract.ErrInput) {
		t.Fatalf("issue cursor from another query: %v", err)
	}

	discussionFilter := discussion.Filter{Query: topic.Title}
	discussionPage, err := discussions.List(ctx, actor, local, discussionFilter)
	if err != nil || len(discussionPage.Items) != 0 || discussionPage.NextCursor == "" {
		t.Fatalf("filtered discussion page: %+v, %v", discussionPage, err)
	}
	discussionFilter.Cursor = discussionPage.NextCursor
	discussionPage, err = discussions.List(ctx, actor, local, discussionFilter)
	if err != nil || len(discussionPage.Items) != 1 || discussionPage.Items[0].ID != thread.ID {
		t.Fatalf("continued discussion page: %+v, %v", discussionPage, err)
	}

	t.Run("assignment and close reason survive reload and reopen", func(t *testing.T) {
		reason := "not_planned"
		update := issuecontract.Update{Content: content, State: "closed", ExpectedVersion: classifiedIssue.Version, CloseReason: &reason, AssigneeIDs: &[]string{actor}}
		outsider := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		update.AssigneeIDs = &[]string{outsider}
		if _, err := issues.Update(ctx, actor, local, work.ID, update); !errors.Is(err, issuecontract.ErrNotFound) {
			t.Fatalf("ineligible assignment: %v", err)
		}
		update.AssigneeIDs = &[]string{actor}
		closed, err := issues.Update(ctx, actor, local, work.ID, update)
		if err != nil {
			t.Fatal(err)
		}
		stored, err := issues.Get(ctx, actor, local, work.ID)
		if err != nil || stored.CloseReason != reason || !slices.Equal(stored.AssigneeIDs, []string{actor}) {
			t.Fatalf("persisted closure: %+v %v", stored, err)
		}
		update.State, update.CloseReason, update.AssigneeIDs, update.ExpectedVersion = "open", nil, nil, closed.Version
		reopened, err := issues.Update(ctx, actor, local, work.ID, update)
		if err != nil || reopened.CloseReason != "" || !slices.Equal(reopened.AssigneeIDs, []string{actor}) {
			t.Fatalf("reopen: %+v %v", reopened, err)
		}
		history, err := root.Collection("repositories").Doc(local).Collection("issues").Doc(work.ID).Collection("changes").Doc(fmt.Sprint(reopened.Version)).Get(ctx)
		if err != nil || history.Data()["priorCloseReason"] != reason {
			t.Fatalf("reopen history: %v %v", history, err)
		}
	})
}

type repositoryTestActor string

func (actor repositoryTestActor) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	return string(actor), "", true
}

func TestExploreVisibilityDoesNotGrantProtectedRepositoryAccess(t *testing.T) {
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
	store := newRepositoryRuntime(db, root.ID, repocomposition.Dependencies{})
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const reader = repositoryTestActor("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	visible, private, inactive := strings.Repeat("1", 32), strings.Repeat("2", 32), strings.Repeat("3", 32)
	for _, id := range []string{visible, private, inactive} {
		if err := store.CreateRepository(ctx, owner, id, "alpha", "USER", owner, "fixture-"+id); err != nil {
			t.Fatal(err)
		}
	}
	repositories := root.Collection("repositories")
	if _, err := repositories.Doc(visible).Update(ctx, []firestore.Update{{Path: "visibility", Value: "public"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := repositories.Doc(inactive).Update(ctx, []firestore.Update{
		{Path: "visibility", Value: "public"}, {Path: "status", Value: "INACTIVE"},
	}); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	explorecomposition.Register(mux, searchcomposition.Repositories(store.Repositories), reader)
	repocomposition.Register(mux, store.Repositories, reader)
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
	if _, err := repositories.Doc(visible).Update(ctx, []firestore.Update{{Path: "visibility", Value: "private"}}); err != nil {
		t.Fatal(err)
	}
	withdrawn := httptest.NewRecorder()
	mux.ServeHTTP(withdrawn, httptest.NewRequest(http.MethodGet, "/api/v1/explore?type=repository&q=alpha", nil))
	var next publicapi.ExplorePage
	if err := json.Unmarshal(withdrawn.Body.Bytes(), &next); err != nil || withdrawn.Code != http.StatusOK || len(next.Items) != 0 {
		t.Fatalf("withdrawn results: %d %s (%v)", withdrawn.Code, withdrawn.Body, err)
	}

}

func TestIssueAndMilestoneRoleRevocation(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-repository-roles")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	actor := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const org = "11111111-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	rid := strings.Repeat("1", 32)
	store := newRepositoryRuntime(client, client.Collection("channels").NewDoc().ID, repocomposition.Dependencies{FormalOwners: func(_ *firestore.Transaction, _ *firestore.DocumentRef, id string) ([]string, error) {
		if id == org {
			return []string{owner}, nil
		}
		return nil, nil
	}})
	if err := store.CreateRepository(ctx, owner, rid, "roles", "ORGANIZATION", org, "fixture-"+rid); err != nil {
		t.Fatal(err)
	}
	labels, goals := newRepositoryContentStores(store)
	issues := newIssues(labels, goals, store)
	milestones := goals
	content := issuecontract.Content{Title: "Inspect"}
	item, err := issues.Create(ctx, owner, rid, "create-issue-role", content)
	if err != nil {
		t.Fatal(err)
	}
	goalContent := milestone.Content{Title: "Release"}
	goal, err := milestones.Create(ctx, owner, rid, "create-goal-role", goalContent)
	if err != nil {
		t.Fatal(err)
	}
	setRole := func(role authorizationdomain.RepositoryRole) {
		t.Helper()
		if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, role); err != nil {
			t.Fatal(err)
		}
	}
	setRole("read")
	authored, err := issues.Create(ctx, actor, rid, "create-author-lifecycle", content)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	issuecomposition.Register(mux, issues, repositoryTestActor(actor))
	editBody := func(repositoryID, id string, version int64, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/repositories/"+repositoryID+"/issues/"+id, strings.NewReader(fmt.Sprintf(`{"title":"new title","body":"new body","state":"open","expectedVersion":%d}`, version)))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("issue text edit: %d %s, want %d", response.Code, response.Body, want)
		}
	}
	for _, role := range []authorizationdomain.RepositoryRole{"read", "triage", "moderate", "write", "maintain", "admin"} {
		setRole(role)
		editBody(rid, item.ID, item.Version, 403)
	}
	preserved, err := issues.Get(ctx, owner, rid, item.ID)
	if err != nil || !reflect.DeepEqual(preserved, item) {
		t.Fatalf("non-author changed issue: %+v %v", preserved, err)
	}
	ownerViewBeforeRevocation, err := issues.Get(ctx, owner, rid, authored.ID)
	if err != nil || !ownerViewBeforeRevocation.CanViewAssignee || authored.CanViewAssignee {
		t.Fatalf("unexpected owner/reader assignment visibility: %v", err)
	}
	otherRepository := strings.Repeat("2", 32)
	if err := store.CreateRepository(ctx, actor, otherRepository, "other", "USER", actor, "fixture-"+otherRepository); err != nil {
		t.Fatal(err)
	}
	editBody(otherRepository, authored.ID, authored.Version, 404)
	setRole("")
	editBody(rid, authored.ID, authored.Version, 404)
	preserved, err = issues.Get(ctx, owner, rid, authored.ID)
	if err != nil || !reflect.DeepEqual(preserved, ownerViewBeforeRevocation) {
		t.Fatalf("revoked author changed issue: %+v %v", preserved, err)
	}
	setRole("read")
	editBody(rid, authored.ID, authored.Version, 200)
	priorVersion := authored.Version
	authored, err = issues.Get(ctx, owner, rid, authored.ID)
	if err != nil || authored.Version != priorVersion+1 || authored.Title != "new title" || authored.Body != "new body" {
		t.Fatalf("authorized edit: %+v %v", authored, err)
	}
	for _, transition := range []struct{ state, reason string }{
		{"closed", "completed"}, {"closed", "not_planned"}, {"open", ""},
	} {
		change := issuecontract.Update{Content: content, ExpectedVersion: authored.Version, State: transition.state}
		if transition.reason != "" {
			change.CloseReason = &transition.reason
		}
		setRole("")
		if _, err := issues.Update(ctx, actor, rid, authored.ID, change); !errors.Is(err, issuecontract.ErrNotFound) {
			t.Fatalf("revoked author: %v", err)
		}
		persisted, err := issues.Get(ctx, owner, rid, authored.ID)
		if err != nil || persisted.Version != authored.Version || persisted.State != authored.State || persisted.CloseReason != authored.CloseReason {
			t.Fatalf("denied transition changed issue: %+v %v", persisted, err)
		}
		setRole("read")
		authored, err = issues.Update(ctx, actor, rid, authored.ID, change)
		if err != nil || authored.Version != change.ExpectedVersion+1 || authored.State != transition.state || authored.CloseReason != transition.reason {
			t.Fatalf("current author: %+v %v", authored, err)
		}
	}
	update := issuecontract.Update{Content: content, ExpectedVersion: item.Version, State: item.State, AssigneeIDs: &[]string{actor}}
	if _, err := issues.Update(ctx, actor, rid, item.ID, update); !errors.Is(err, issuecontract.ErrNotFound) {
		t.Fatalf("reader assigned issue: %v", err)
	}
	setRole("triage")
	assigned, err := issues.Update(ctx, actor, rid, item.ID, update)
	if err != nil || !slices.Equal(assigned.AssigneeIDs, []string{actor}) || assigned.Version != item.Version+1 {
		t.Fatalf("triage assignment: %+v %v", assigned, err)
	}
	change := milestone.Update{Content: goalContent, State: "completed", ExpectedVersion: goal.Version}
	if _, err := milestones.Update(ctx, actor, rid, goal.ID, change); !errors.Is(err, milestone.ErrNotFound) {
		t.Fatalf("triage edited milestone: %v", err)
	}
	if _, err := milestones.Create(ctx, actor, rid, "denied-create-goal", goalContent); !errors.Is(err, milestone.ErrNotFound) {
		t.Fatalf("triage created milestone: %v", err)
	}
	setRole("moderate")
	updated, err := milestones.Update(ctx, actor, rid, goal.ID, change)
	if err != nil || updated.Version != goal.Version+1 || !updated.CanEdit {
		t.Fatalf("non-author edit: %+v %v", updated, err)
	}
	stale, err := store.ContentScope(ctx, actor, rid)
	if err != nil {
		t.Fatal(err)
	}
	staleMilestones := newRepositoryMilestones(store, func(context.Context, string, string) (repository.ContentScope, error) {
		return stale, nil
	})
	setRole("read")
	downgraded, err := staleMilestones.Get(ctx, actor, rid, goal.ID)
	if err != nil || downgraded.CanEdit {
		t.Fatalf("downgraded role: %+v %v", downgraded, err)
	}
	page, err := staleMilestones.List(ctx, actor, rid, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].CanEdit {
		t.Fatalf("downgraded listing: %+v %v", page, err)
	}
	setRole("")
	if _, err := staleMilestones.Get(ctx, actor, rid, goal.ID); !errors.Is(err, milestone.ErrNotFound) {
		t.Fatalf("stale detail: %v", err)
	}
	if page, err := staleMilestones.List(ctx, actor, rid, ""); !errors.Is(err, milestone.ErrNotFound) || len(page.Items) != 0 {
		t.Fatalf("stale list: %+v %v", page, err)
	}
	if _, err := issues.Get(ctx, actor, rid, item.ID); !errors.Is(err, issuecontract.ErrNotFound) {
		t.Fatalf("revoked read: %v", err)
	}
	change.State = "open"
	change.ExpectedVersion = updated.Version
	if _, err := milestones.Update(ctx, actor, rid, goal.ID, change); !errors.Is(err, milestone.ErrNotFound) {
		t.Fatalf("revoked update: %v", err)
	}
	current, err := milestones.Get(ctx, owner, rid, goal.ID)
	if err != nil || current.Version != updated.Version || current.State != updated.State {
		t.Fatalf("denial changed milestone: %+v %v", current, err)
	}
	if foreign, err := milestones.List(ctx, actor, otherRepository, ""); err != nil || len(foreign.Items) != 0 {
		t.Fatalf("foreign milestone list: %+v %v", foreign, err)
	}
	if _, err := milestones.Get(ctx, actor, otherRepository, goal.ID); !errors.Is(err, milestone.ErrNotFound) {
		t.Fatalf("foreign milestone detail: %v", err)
	}
	if _, err := milestones.Update(ctx, actor, otherRepository, goal.ID, change); !errors.Is(err, milestone.ErrNotFound) {
		t.Fatalf("foreign milestone update: %v", err)
	}
	const createKey = "actor-milestone-create"
	setRole("moderate")
	created, err := milestones.Create(ctx, actor, rid, createKey, goalContent)
	if err != nil {
		t.Fatal(err)
	}
	independent, err := milestones.Create(ctx, actor, otherRepository, createKey, goalContent)
	if err != nil || independent.ID == created.ID || independent.RepositoryID != otherRepository {
		t.Fatalf("cross-repository milestone creation: %+v %v", independent, err)
	}
	setRole("")
	if _, err := staleMilestones.Create(ctx, actor, rid, createKey, goalContent); !errors.Is(err, milestone.ErrNotFound) {
		t.Fatalf("revoked replay: %v", err)
	}
	parent := client.Collection("channels").Doc(store.channel).Collection("repositories").Doc(rid)
	snapshot := func() map[string]map[string]any {
		t.Helper()
		result := map[string]map[string]any{}
		for _, collection := range []*firestore.CollectionRef{parent.Collection("milestones"), parent.Collection("milestonesCreationReceipts"), parent.Collection("milestones").Doc(goal.ID).Collection("changes")} {
			docs, err := collection.Documents(ctx).GetAll()
			if err != nil {
				t.Fatal(err)
			}
			for _, doc := range docs {
				result[doc.Ref.Path] = doc.Data()
			}
		}
		return result
	}
	for _, step := range []struct{ state, title string }{{"open", "Release"}, {"open", "Edited release"}, {"completed", "Edited release"}} {
		before := snapshot()
		change.State, change.Title, change.ExpectedVersion = step.state, step.title, current.Version
		if _, err := staleMilestones.Update(ctx, actor, rid, goal.ID, change); !errors.Is(err, milestone.ErrNotFound) {
			t.Fatalf("stale milestone update: %v", err)
		}
		if _, err := staleMilestones.Create(ctx, actor, rid, "new-denied-create", goalContent); !errors.Is(err, milestone.ErrNotFound) {
			t.Fatalf("stale milestone create: %v", err)
		}
		if !reflect.DeepEqual(before, snapshot()) {
			t.Fatal("denial changed milestone, audit or receipt")
		}
		setRole("moderate")
		current, err = milestones.Update(ctx, actor, rid, goal.ID, change)
		if err != nil || current.Version != change.ExpectedVersion+1 || current.Title != step.title || current.State != step.state {
			t.Fatalf("restored milestone update: %+v %v", current, err)
		}
		setRole("")
	}
	setRole("moderate")
	replay, err := milestones.Create(ctx, actor, rid, createKey, goalContent)
	if err != nil || replay.ID != created.ID {
		t.Fatalf("restored milestone replay: %+v %v", replay, err)
	}

}

// Exercise the HTTP contract and the transaction against the same live grant.
func TestRepositoryContentHTTPRoleMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	t.Setenv("OBJECT_QUANTITY_PUBSUB_TOPIC", "matrix-fixture")
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-role-matrix")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const actor = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const org = "11111111-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const colleague = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	seedRepositoryTestAccounts(t, client, owner, actor, colleague)
	channel := client.Collection("channels").NewDoc().ID
	deps := repositoryDependencies(client, channel, orgcomposition.New(client, channel, orgcomposition.Dependencies{ParentIDs: membershipdb.ParentIDs}))
	deps.FormalOwners = func(_ *firestore.Transaction, _ *firestore.DocumentRef, id string) ([]string, error) {
		if id == org {
			return []string{owner}, nil
		}
		return nil, nil
	}
	store := newRepositoryRuntime(client, channel, deps)
	labels, goals := newRepositoryContentStores(store)
	issues := newIssues(labels, goals, store)
	miles := goals
	mux := http.NewServeMux()
	auth := repositoryTestActor(actor)
	repocomposition.Register(mux, store.Repositories, auth)
	issuecomposition.Register(mux, issues, auth)
	labelcomposition.Register(mux, labels, auth)
	milestonecomposition.Register(mux, miles, auth)
	topics := newDiscussions(labels, store)
	objects := newObjects(store)
	ownerMux := http.NewServeMux()
	repocomposition.Register(ownerMux, store.Repositories, repositoryTestActor(owner))
	createSpace := func(repositoryID, key, name string) (publicapi.RepositorySpace, error) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/repositories/"+repositoryID+"/spaces", strings.NewReader(fmt.Sprintf(`{"name":%q}`, name)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		ownerMux.ServeHTTP(rec, req)
		var item publicapi.RepositorySpace
		if rec.Code != http.StatusOK {
			return item, fmt.Errorf("create space: %d %s", rec.Code, rec.Body)
		}
		err := json.Unmarshal(rec.Body.Bytes(), &item)
		return item, err
	}
	discussioncomposition.Register(mux, topics, auth)
	objectcomposition.Register(mux, objects, auth)
	const otherRepo = "ffffffffffffffffffffffffffffffff"
	if err := store.CreateRepository(ctx, owner, otherRepo, "private", "USER", owner, "fixture-"+otherRepo); err != nil {
		t.Fatal(err)
	}
	foreignObject, err := objects.Create(ctx, owner, otherRepo, "foreign-object-key", objectcontract.Content{Name: "private object", Type: objectcontract.TypeWork})
	if err != nil {
		t.Fatal(err)
	}
	foreignTemplate, err := objects.CreateTemplate(ctx, owner, otherRepo, "foreign-template-key", objectcontract.TemplateCreation{Name: "private kit", Nodes: []objectcontract.TemplateNode{{ID: "root", Name: "private root"}}})
	if err != nil {
		t.Fatal(err)
	}
	foreignSpace, err := createSpace(otherRepo, "foreign-space-seed", "Private")
	if err != nil {
		t.Fatal(err)
	}
	foreignTopic, err := topics.Create(ctx, owner, otherRepo, "foreign-topic-key", discussion.Content{Title: "foreign"})
	if err != nil {
		t.Fatal(err)
	}
	foreignComment, err := topics.CreateComment(ctx, owner, otherRepo, foreignTopic.ID, "foreign-comment-key", "foreign")
	if err != nil {
		t.Fatal(err)
	}
	foreignLabel, err := labels.Create(ctx, owner, otherRepo, "foreign-label-key", "private")
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct {
		role                   authorizationdomain.RepositoryRole
		read, triage, moderate bool
	}{
		{"", false, false, false}, {"read", true, false, false}, {"triage", true, true, false}, {"moderate", true, true, true}, {"write", true, true, true}, {"maintain", true, true, true}, {"admin", true, true, true},
	} {
		t.Run("role-"+string(tc.role), func(t *testing.T) {
			rid := fmt.Sprintf("%032x", i+1)
			if err := store.CreateRepository(ctx, owner, rid, "roles", "ORGANIZATION", org, "fixture-"+rid); err != nil {
				t.Fatal(err)
			}
			if tc.role != "" {
				if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, tc.role); err != nil {
					t.Fatal(err)
				}
			}
			issue, err := issues.Create(ctx, owner, rid, "create-issue-seed", issuecontract.Content{Title: "original"})
			if err != nil {
				t.Fatal(err)
			}
			mile, err := miles.Create(ctx, owner, rid, "create-milestone-seed", milestone.Content{Title: "original"})
			if err != nil {
				t.Fatal(err)
			}
			label, err := labels.Create(ctx, owner, rid, "create-label-seed", "original")
			if err != nil {
				t.Fatal(err)
			}
			topic, err := topics.Create(ctx, owner, rid, "create-topic-seed", discussion.Content{Title: "original"})
			if err != nil {
				t.Fatal(err)
			}
			object, err := objects.Create(ctx, owner, rid, "create-object-seed", objectcontract.Content{Name: "Pump", Type: objectcontract.TypeWork, Quantity: "1", Unit: "SET"})
			if err != nil {
				t.Fatal(err)
			}
			tmpl, err := objects.CreateTemplate(ctx, owner, rid, "matrix-template-create", objectcontract.TemplateCreation{Name: "kit", Nodes: []objectcontract.TemplateNode{{ID: "root", Name: "Main"}}})
			if err != nil {
				t.Fatal(err)
			}
			space, err := createSpace(rid, "create-space-seed", "Main")
			if err != nil {
				t.Fatal(err)
			}
			callFor := func(repositoryID, method, path, body string, want int) string {
				t.Helper()
				req := httptest.NewRequest(method, strings.TrimSuffix("/api/v1/repositories/"+repositoryID+"/"+path, "/"), strings.NewReader(body))
				if body != "" {
					req.Header.Set("Content-Type", "application/json")
				}
				if method == "POST" {
					req.Header.Set("Idempotency-Key", "role-matrix-create-"+firestorekey.Digest([]byte(path))[:16])
				}
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, req)
				if w.Code != want {
					t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
				}
				return w.Body.String()
			}
			call := func(method, path, body string, allowed bool) string {
				t.Helper()
				want := http.StatusNotFound
				if allowed {
					want = http.StatusOK
				}
				return callFor(rid, method, path, body, want)
			}
			checkRepositoryReads := func(wantVisible bool) {
				t.Helper()
				body := call("GET", "", "", wantVisible)
				if wantVisible {
					var item publicapi.Repository
					if err := json.Unmarshal([]byte(body), &item); err != nil || item.Id != rid {
						t.Fatalf("invalid repository detail: %s (%v)", body, err)
					}
				} else if strings.Contains(body, rid) {
					t.Fatal("denied detail exposed the repository ID")
				}
				callFor(otherRepo, "GET", "", "", http.StatusNotFound)
				listed := httptest.NewRecorder()
				mux.ServeHTTP(listed, httptest.NewRequest("GET", "/api/v1/repositories", nil))
				var page publicapi.RepositoryPage
				if err := json.Unmarshal(listed.Body.Bytes(), &page); listed.Code != http.StatusOK || err != nil {
					t.Fatalf("repository list: %d %s (%v)", listed.Code, listed.Body, err)
				}
				found := false
				for _, item := range page.Items {
					if item.Id == otherRepo {
						t.Fatal("list exposed a private repository")
					}
					found = found || item.Id == rid
				}
				if found != wantVisible {
					t.Fatalf("repository list contains %s: %t, want %t", rid, found, wantVisible)
				}
			}
			for _, path := range []string{"", "objects", "objects?parentId=" + object.ID, "object-templates", "object-templates/" + tmpl.ID, "statistics", "discussions", "discussions/" + topic.ID, "discussions/" + topic.ID + "/comments", "objects/" + object.ID, "object-quantity-changes", "spaces/" + space.Id, "issues", "issues/" + issue.ID, "milestones", "milestones/" + mile.ID, "labels"} {
				call("GET", path, "", tc.read)
			}
			call("GET", "objects/"+foreignObject.ID, "", false)
			call("GET", "object-templates/"+foreignTemplate.ID, "", false)
			if tc.read {
				child, err := objects.Create(ctx, owner, rid, "child-object-key", objectcontract.Content{Name: "child", ParentID: object.ID, Type: objectcontract.TypeWork})
				if err != nil {
					t.Fatal(err)
				}
				update := objectcontract.Update{Content: object.Content, ExpectedVersion: object.Version}
				update.Quantity = "2"
				if _, err := objects.Update(ctx, owner, rid, object.ID, update); err != nil {
					t.Fatal(err)
				}
				for _, check := range []struct{ path, present, absent string }{
					{"objects", object.ID, foreignObject.ID},
					{"objects?parentId=" + object.ID, child.ID, foreignObject.ID},
					{"objects?parentId=" + foreignObject.ID, `"items":[]`, child.ID},
					{"object-quantity-changes", object.ID, foreignObject.ID},
					{"object-templates", tmpl.ID, foreignTemplate.ID},
				} {
					body := call("GET", check.path, "", true)
					if !strings.Contains(body, check.present) || strings.Contains(body, check.absent) {
						t.Fatalf("unexpected scoped result for %s: %s", check.path, body)
					}
				}
			}
			creates := []struct{ path, body string }{
				{"issues", `{"title":"actor issue","body":""}`},
				{"discussions", `{"title":"actor discussion","body":""}`},
				{"discussions/" + topic.ID + "/comments", `{"body":"actor comment"}`},
			}
			repositoryRef := client.Collection("channels").Doc(store.channel).Collection("repositories").Doc(rid)
			t.Run("spaces", func(t *testing.T) {
				if body := call("GET", "spaces", "", tc.read); tc.read &&
					(!strings.Contains(body, space.Id) || strings.Contains(body, foreignSpace.Id)) {
					t.Fatalf("unexpected scoped space list: %s", body)
				}
				call("GET", "spaces/"+foreignSpace.Id, "", false)
				callFor(otherRepo, "GET", "spaces", "", http.StatusNotFound)
				callFor(otherRepo, "GET", "spaces/"+foreignSpace.Id, "", http.StatusNotFound)

				snapshot := func(ref *firestore.DocumentRef) map[string]time.Time {
					t.Helper()
					state := map[string]time.Time{}
					for _, collection := range []string{"spaces", "spaceCreationReceipts"} {
						docs, err := ref.Collection(collection).Documents(ctx).GetAll()
						if err != nil {
							t.Fatal(err)
						}
						for _, doc := range docs {
							state[doc.Ref.Path] = doc.UpdateTime
						}
					}
					return state
				}
				const body = `{"name":"Actor space"}`
				foreignRef := repositoryRef.Parent.Doc(otherRepo)
				beforeForeign := snapshot(foreignRef)
				callFor(otherRepo, "POST", "spaces", body, http.StatusNotFound)
				if !reflect.DeepEqual(beforeForeign, snapshot(foreignRef)) {
					t.Fatal("cross-repository space creation changed data")
				}

				before := snapshot(repositoryRef)
				canCreate := tc.role == authorizationdomain.RoleWrite || tc.role == authorizationdomain.RoleMaintain || tc.role == authorizationdomain.RoleAdmin
				created := call("POST", "spaces", body, canCreate)
				if !canCreate {
					if !reflect.DeepEqual(before, snapshot(repositoryRef)) {
						t.Fatal("denied creation changed spaces or receipts")
					}
					return
				}
				var item publicapi.RepositorySpace
				if err := json.Unmarshal([]byte(created), &item); err != nil || item.Id == "" || len(snapshot(repositoryRef)) != len(before)+2 {
					t.Fatalf("creation must write one space and one receipt: %s (%v)", created, err)
				}
				if detail := call("GET", "spaces/"+item.Id, "", true); !strings.Contains(detail, item.Id) {
					t.Fatalf("created space missing from detail: %s", detail)
				}
				stable := snapshot(repositoryRef)
				if replay := call("POST", "spaces", body, true); replay != created || !reflect.DeepEqual(stable, snapshot(repositoryRef)) {
					t.Fatal("space replay changed data or response")
				}
				if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, ""); err != nil {
					t.Fatal(err)
				}
				call("GET", "spaces", "", false)
				call("GET", "spaces/"+item.Id, "", false)
				call("POST", "spaces", body, false)
				if !reflect.DeepEqual(stable, snapshot(repositoryRef)) {
					t.Fatal("revoked space creation changed data")
				}
				if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, tc.role); err != nil {
					t.Fatal(err)
				}
			})
			t.Run("object_template_mutations", func(t *testing.T) {
				const templateBody = `{"name":"matrix template","nodes":[{"id":"root","name":"Main"}]}`
				seedPersonal := func(actorID, key string) publicapi.ObjectTemplate {
					t.Helper()
					personal := http.NewServeMux()
					objectcomposition.Register(personal, objects, repositoryTestActor(actorID))
					r := httptest.NewRequest(http.MethodPost, "/api/v1/object-templates", strings.NewReader(templateBody))
					r.Header.Set("Idempotency-Key", key)
					r.Header.Set("Content-Type", "application/json")
					w := httptest.NewRecorder()
					personal.ServeHTTP(w, r)
					var item publicapi.ObjectTemplate
					if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &item) != nil || item.Id == "" {
						t.Fatalf("seed personal template: %d %s", w.Code, w.Body)
					}
					return item
				}
				owned := seedPersonal(actor, "personal-matrix-"+rid)
				foreign := seedPersonal(owner, "foreign-matrix-"+rid)
				snapshot := func() map[string]time.Time {
					out := map[string]time.Time{}
					for _, ref := range []*firestore.DocumentRef{repositoryRef, repositoryRef.Parent.Doc(otherRepo)} {
						for _, name := range []string{"objectTemplates", "objectTemplateCreationReceipts", "objectTemplateInstanceReceipts", "objects", "objectCreationReceipts", "counters", "resourceNumbers"} {
							docs, err := ref.Collection(name).Documents(ctx).GetAll()
							if err != nil {
								t.Fatal(err)
							}
							for _, doc := range docs {
								out[doc.Ref.Path] = doc.UpdateTime
							}
						}
					}
					libraries := repositoryRef.Parent.Parent.Collection("personalObjectTemplateLibraries")
					for _, personal := range []publicapi.ObjectTemplate{owned, foreign} {
						ref := libraries.Doc(firestorekey.JSONDigest(personal.CreatorId)).Collection("objectTemplates").Doc(personal.Id)
						doc, err := ref.Get(ctx)
						if err != nil {
							t.Fatal(err)
						}
						out[ref.Path] = doc.UpdateTime
					}
					return out
				}
				for _, op := range []struct{ name, path, body, foreignPath, templateID string }{
					{"create", "object-templates", templateBody, "", ""},
					{"instantiate_repository", "object-templates/" + tmpl.ID + "/instances", `{}`, "object-templates/" + foreignTemplate.ID + "/instances", tmpl.ID},
					{"instantiate_personal", "object-templates/" + owned.Id + "/instances?scope=personal", `{"nodes":[{"id":"root","name":"Main"}],"templateVersion":1}`, "object-templates/" + foreign.Id + "/instances?scope=personal", owned.Id},
				} {
					t.Run(op.name, func(t *testing.T) {
						before := snapshot()
						canWrite := tc.role == "write" || tc.role == "maintain" || tc.role == "admin"
						callFor(otherRepo, http.MethodPost, op.path, op.body, http.StatusNotFound)
						if op.foreignPath != "" {
							callFor(rid, http.MethodPost, op.foreignPath, op.body, http.StatusNotFound)
							foreignParent := strings.TrimSuffix(op.body, "}")
							if foreignParent != "{" {
								foreignParent += ","
							}
							foreignParent += fmt.Sprintf(`"parentId":%q}`, foreignObject.ID)
							callFor(rid, http.MethodPost, op.path, foreignParent, http.StatusNotFound)
						}
						if canWrite && op.name == "instantiate_personal" {
							callFor(rid, http.MethodPost, op.path, strings.Replace(op.body, `"templateVersion":1`, `"templateVersion":2`, 1), http.StatusConflict)
						}
						if !reflect.DeepEqual(before, snapshot()) {
							t.Fatal("foreign scope or source changed objects, templates or receipts")
						}
						if canWrite {
							first := callFor(rid, http.MethodPost, op.path, op.body, http.StatusOK)
							if op.templateID == "" {
								var template publicapi.ObjectTemplate
								if json.Unmarshal([]byte(first), &template) != nil || template.Id == "" || template.RepositoryId != rid || template.CreatorId != actor {
									t.Fatalf("incorrect template scope: %s", first)
								}
							} else {
								var instance publicapi.ObjectTemplateInstance
								if json.Unmarshal([]byte(first), &instance) != nil || len(instance.ObjectIds) != 1 || instance.RootObjectId != instance.ObjectIds[0] || instance.TemplateId != op.templateID || instance.TemplateVersion != 1 {
									t.Fatalf("incorrect template provenance: %s", first)
								}
								object, err := repositoryRef.Collection("objects").Doc(instance.RootObjectId).Get(ctx)
								if err != nil || object.Data()["creatorId"] != actor || object.Data()["templateId"] != op.templateID {
									t.Fatalf("object did not retain creator and template provenance: %v", err)
								}
							}
							stable := snapshot()
							if len(stable) != len(before)+2 {
								t.Fatalf("expected only one new resource and receipt: %s", first)
							}
							for ref, previous := range before {
								if !stable[ref].Equal(previous) {
									t.Fatalf("template operation changed existing resource: %s", ref)
								}
							}
							if replay := callFor(rid, http.MethodPost, op.path, op.body, http.StatusOK); replay != first || !reflect.DeepEqual(stable, snapshot()) {
								t.Fatal("replay did not recover existing result without writing")
							}
						} else {
							callFor(rid, http.MethodPost, op.path, op.body, http.StatusNotFound)
							if !reflect.DeepEqual(before, snapshot()) {
								t.Fatal("read-only role changed objects, templates or receipts")
							}
						}
						stable := snapshot()
						if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, ""); err != nil {
							t.Fatal(err)
						}
						callFor(rid, http.MethodPost, op.path, op.body, http.StatusNotFound)
						if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, tc.role); err != nil {
							t.Fatal(err)
						}
						if _, err := repositoryRef.Update(ctx, []firestore.Update{{Path: "status", Value: "INACTIVE"}}); err != nil {
							t.Fatal(err)
						}
						callFor(rid, http.MethodPost, op.path, op.body, http.StatusNotFound)
						if _, err := repositoryRef.Update(ctx, []firestore.Update{{Path: "status", Value: "ACTIVE"}}); err != nil {
							t.Fatal(err)
						}
						if !reflect.DeepEqual(stable, snapshot()) {
							t.Fatal("revoked or inactive repository changed template data")
						}
					})
				}
			})
			t.Run("object_creation", func(t *testing.T) {
				foreignRef := repositoryRef.Parent.Doc(otherRepo)
				snapshot := func() map[string]time.Time {
					t.Helper()
					rows := map[string]time.Time{}
					for _, ref := range []*firestore.DocumentRef{repositoryRef, foreignRef} {
						for _, name := range []string{"objects", "objectCreationReceipts", "counters", "resourceNumbers"} {
							docs, err := ref.Collection(name).Documents(ctx).GetAll()
							if err != nil {
								t.Fatal(err)
							}
							for _, doc := range docs {
								rows[doc.Ref.Path] = doc.UpdateTime
							}
						}
					}
					return rows
				}
				canCreate := tc.role == "write" || tc.role == "maintain" || tc.role == "admin"
				for _, test := range []struct{ name, parent string }{{"root", ""}, {"child", object.ID}} {
					t.Run(test.name, func(t *testing.T) {
						call := func(id, parent, key, name string, want int) publicapi.Object {
							t.Helper()
							fields := map[string]string{"name": name, "type": objectcontract.TypeNonWork}
							if parent != "" {
								fields["parentId"] = parent
							}
							data, err := json.Marshal(fields)
							if err != nil {
								t.Fatal(err)
							}
							req := httptest.NewRequest(http.MethodPost, "/api/v1/repositories/"+id+"/objects", strings.NewReader(string(data)))
							req.Header.Set("Content-Type", "application/json")
							req.Header.Set("Idempotency-Key", key)
							rec := httptest.NewRecorder()
							mux.ServeHTTP(rec, req)
							if rec.Code != want {
								t.Fatalf("create %s: got %d want %d: %s", test.name, rec.Code, want, rec.Body)
							}
							var created publicapi.Object
							if want == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &created) != nil {
								t.Fatalf("invalid creation response: %s", rec.Body)
							}
							return created
						}
						key := "creation-matrix-" + test.name
						before := snapshot()
						call(otherRepo, test.parent, key, test.name, http.StatusNotFound)
						if test.parent != "" {
							call(rid, foreignObject.ID, key, test.name, http.StatusNotFound)
						}
						if !reflect.DeepEqual(before, snapshot()) {
							t.Fatal("cross-repository create wrote data")
						}
						if canCreate {
							created := call(rid, test.parent, key, test.name, http.StatusOK)
							if created.Id == "" || created.CreatorId != actor || created.RepositoryId != rid ||
								(test.parent == "" && created.ParentId != nil) || (test.parent != "" && (created.ParentId == nil || *created.ParentId != test.parent)) {
								t.Fatalf("incorrect created scope: %+v", created)
							}
							stable := snapshot()
							if len(stable) != len(before)+2 {
								t.Fatal("create should add only the new object and receipt")
							}
							for path, version := range before {
								if !stable[path].Equal(version) {
									t.Fatalf("create modified an existing object, receipt or number: %s", path)
								}
							}
							if replay := call(rid, test.parent, key, test.name, http.StatusOK); replay.Id != created.Id {
								t.Fatal("replay produced a different object")
							}
							call(rid, test.parent, key, "different", http.StatusConflict)
							if !reflect.DeepEqual(stable, snapshot()) {
								t.Fatal("retry changed data")
							}
						} else {
							call(rid, test.parent, key, test.name, http.StatusNotFound)
							if !reflect.DeepEqual(before, snapshot()) {
								t.Fatal("unprivileged create wrote data")
							}
						}
						stable := snapshot()
						if _, err := repositoryRef.Update(ctx, []firestore.Update{{Path: "status", Value: "INACTIVE"}}); err != nil {
							t.Fatal(err)
						}
						call(rid, test.parent, key, test.name, http.StatusNotFound)
						if _, err := repositoryRef.Update(ctx, []firestore.Update{{Path: "status", Value: "ACTIVE"}}); err != nil {
							t.Fatal(err)
						}
						if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, ""); err != nil {
							t.Fatal(err)
						}
						call(rid, test.parent, key, test.name, http.StatusNotFound)
						call(rid, test.parent, key+"-new", test.name, http.StatusNotFound)
						if !reflect.DeepEqual(stable, snapshot()) {
							t.Fatal("inactive or revoked create wrote data")
						}
						if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, tc.role); err != nil {
							t.Fatal(err)
						}
					})
				}
			})
			commentParent := repositoryRef.Collection("discussions").Doc(topic.ID)
			contentSnapshot := func() map[string]time.Time {
				t.Helper()
				out := map[string]time.Time{}
				for _, collection := range []*firestore.CollectionRef{
					repositoryRef.Collection("issues"), repositoryRef.Collection("discussions"),
					repositoryRef.Collection("resourceNumbers"), repositoryRef.Collection("counters"), repositoryRef.Collection("resourceCreationReceipts"),
					commentParent.Collection("comments"), commentParent.Collection("commentCreationReceipts"),
				} {
					docs, err := collection.Documents(ctx).GetAll()
					if err != nil {
						t.Fatal(err)
					}
					for _, doc := range docs {
						out[doc.Ref.Path] = doc.UpdateTime
					}
				}
				return out
			}
			for _, create := range creates {
				allowed := tc.read && (create.path == "issues" || tc.role != authorizationdomain.RoleModerate)
				before := contentSnapshot()
				call("POST", create.path, create.body, allowed)
				if !allowed && !reflect.DeepEqual(before, contentSnapshot()) {
					t.Fatal("denied creation changed resources, numbering or receipts")
				}
			}
			if tc.read {
				res := httptest.NewRecorder()
				mux.ServeHTTP(res, httptest.NewRequest("GET", "/api/v1/repositories/"+rid, nil))
				var repo publicapi.Repository
				if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &repo) != nil || repo.CanParticipateInDiscussions == nil || *repo.CanParticipateInDiscussions != (tc.role != authorizationdomain.RoleModerate) {
					t.Fatal("role capability disagrees with discussion operations")
				}
			}
			t.Run("discussion_mutations", func(t *testing.T) {
				if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, "write"); err != nil {
					t.Fatal(err)
				}
				post, err := topics.Create(ctx, actor, rid, "matrix-authored-discussion", discussion.Content{Title: "authored"})
				if err != nil {
					t.Fatal(err)
				}
				authored, err := topics.CreateComment(ctx, actor, rid, topic.ID, "matrix-authored-comment", "original")
				if err != nil {
					t.Fatal(err)
				}
				peer, err := topics.CreateComment(ctx, owner, rid, topic.ID, "matrix-peer-comment", "original")
				if err != nil {
					t.Fatal(err)
				}
				if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, tc.role); err != nil {
					t.Fatal(err)
				}

				postPath := "discussions/" + post.ID
				topicPath := "discussions/" + topic.ID
				commentPath := topicPath + "/comments/" + authored.ID
				peerPath := topicPath + "/comments/" + peer.ID
				foreignPath := "discussions/" + foreignTopic.ID
				foreignCommentPath := foreignPath + "/comments/" + foreignComment.ID
				beforeWrites := func() map[string]time.Time {
					t.Helper()
					state := map[string]time.Time{}
					foreignRepository := repositoryRef.Parent.Doc(otherRepo)
					for _, ref := range []*firestore.DocumentRef{
						repositoryRef.Collection("discussions").Doc(post.ID), commentParent,
						commentParent.Collection("comments").Doc(authored.ID), commentParent.Collection("comments").Doc(peer.ID),
						foreignRepository.Collection("discussions").Doc(foreignTopic.ID),
						foreignRepository.Collection("discussions").Doc(foreignTopic.ID).Collection("comments").Doc(foreignComment.ID),
					} {
						doc, err := ref.Get(ctx)
						if err != nil {
							t.Fatal(err)
						}
						state[ref.Path] = doc.UpdateTime
						revisions, err := ref.Collection("changes").Documents(ctx).GetAll()
						if err != nil {
							t.Fatal(err)
						}
						for _, row := range revisions {
							state[row.Ref.Path] = row.UpdateTime
						}
					}
					return state
				}
				text := func(title, body string, version int) string {
					return fmt.Sprintf(`{"title":%q,"body":%q,"expectedVersion":%d}`, title, body, version)
				}
				classify := func(labelID string, version int) string {
					return fmt.Sprintf(`{"title":"original","body":"","labelIds":[%q],"expectedVersion":%d}`, labelID, version)
				}
				comment := func(version int) string {
					return fmt.Sprintf(`{"body":"edited","expectedVersion":%d}`, version)
				}
				for _, action := range []struct {
					name, path, foreignPath, foreignPayload, otherPath, otherPayload string
					allowed                                                          bool
					payload                                                          func(int) string
					verify                                                           func(*testing.T)
				}{
					{"body", postPath, foreignPath, text("foreign", "edited", 1), topicPath, text("original", "unauthorized", 1), tc.read,
						func(v int) string { return text("authored", "edited", v) }, func(t *testing.T) {
							row, err := topics.Get(ctx, owner, rid, post.ID)
							if err != nil || row.Body != "edited" || row.Version != 2 {
								t.Fatalf("edited topic: %+v %v", row, err)
							}
						}},
					{"classification", topicPath, foreignPath, text("foreign", "edited", 1), "", "", tc.triage,
						func(v int) string { return classify(label.ID, v) }, func(t *testing.T) {
							row, err := topics.Get(ctx, owner, rid, topic.ID)
							if err != nil || row.Body != "" || row.Version != 2 || !slices.Equal(row.LabelIDs, []string{label.ID}) {
								t.Fatalf("classified topic: %+v %v", row, err)
							}
						}},
					{"comment", commentPath, foreignCommentPath, comment(1), peerPath, comment(1), tc.read, comment, func(t *testing.T) {
						rows, err := topics.ListComments(ctx, owner, rid, topic.ID, "")
						if err != nil || !slices.ContainsFunc(rows.Items, func(row discussion.Comment) bool {
							return row.ID == authored.ID && row.Body == "edited" && row.Version == 2
						}) {
							t.Fatalf("edited comment: %+v %v", rows, err)
						}
					}},
				} {
					t.Run(action.name, func(t *testing.T) {
						before := beforeWrites()
						callFor(otherRepo, "PATCH", action.foreignPath, action.foreignPayload, 404)
						callFor(rid, "PATCH", action.foreignPath, action.foreignPayload, 404)
						if action.otherPath != "" {
							want := 404
							if tc.read {
								want = 403
							}
							callFor(rid, "PATCH", action.otherPath, action.otherPayload, want)
						}
						if action.name == "classification" && action.allowed {
							callFor(rid, "PATCH", action.path, classify(foreignLabel.ID, 1), 400)
							callFor(rid, "PATCH", action.path, fmt.Sprintf(`{"title":"changed","body":"","expectedVersion":1,"labelIds":[%q]}`, label.ID), 403)
						}
						if !reflect.DeepEqual(before, beforeWrites()) {
							t.Fatal("rejected discussion mutation changed content or revision")
						}
						call("PATCH", action.path, action.payload(1), action.allowed)
						stable := beforeWrites()
						version := 1
						if action.allowed {
							action.verify(t)
							if len(stable) != len(before)+1 {
								t.Fatal("expected exactly one revision")
							}
							callFor(rid, "PATCH", action.path, action.payload(1), 409)
							version++
						} else if !reflect.DeepEqual(before, stable) {
							t.Fatal("denied mutation wrote data")
						}
						if _, err := repositoryRef.Update(ctx, []firestore.Update{{Path: "status", Value: "INACTIVE"}}); err != nil {
							t.Fatal(err)
						}
						callFor(rid, "PATCH", action.path, action.payload(version), 404)
						if _, err := repositoryRef.Update(ctx, []firestore.Update{{Path: "status", Value: "ACTIVE"}}); err != nil {
							t.Fatal(err)
						}
						if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, ""); err != nil {
							t.Fatal(err)
						}
						callFor(rid, "PATCH", action.path, action.payload(version), 404)
						if !reflect.DeepEqual(stable, beforeWrites()) {
							t.Fatal("stale, inactive or revoked change wrote discussion data")
						}
						if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, tc.role); err != nil {
							t.Fatal(err)
						}
					})
				}
			})
			t.Run("repository_address_and_statistics", func(t *testing.T) {
				address := func(v int64) string {
					return fmt.Sprintf(`{"address":{"countryCode":"TW","postalCode":"100","addressLine":"Test"},"expectedVersion":%d}`, v)
				}
				repositoryVersion := func(id string) time.Time {
					t.Helper()
					data, err := client.Collection("channels").Doc(channel).Collection("repositories").Doc(id).Get(ctx)
					if err != nil {
						t.Fatal(err)
					}
					return data.UpdateTime
				}
				foreignVersion := repositoryVersion(otherRepo)
				callFor(otherRepo, "GET", "statistics", "", http.StatusNotFound)
				callFor(otherRepo, "PATCH", "", address(1), http.StatusNotFound)
				if !foreignVersion.Equal(repositoryVersion(otherRepo)) {
					t.Fatal("foreign statistics or address request changed the repository")
				}
				beforeRead := repositoryVersion(rid)
				checkRepositoryReads(tc.read)
				body := call("GET", "statistics", "", tc.read)
				if tc.read {
					var stats publicapi.RepositoryStatistics
					if err := json.Unmarshal([]byte(body), &stats); err != nil ||
						stats.OpenIssues < 1 || stats.Discussions < 1 || stats.Milestones < 1 || stats.ObservedAt.IsZero() {
						t.Fatalf("invalid authorized statistics: %s (%v)", body, err)
					}
				}
				if !beforeRead.Equal(repositoryVersion(rid)) {
					t.Fatal("statistics request changed the repository")
				}
				canWrite := tc.role == "maintain" || tc.role == "admin"
				call("PATCH", "", address(1), canWrite)
				if canWrite {
					var state publicapi.Repository
					if err := json.Unmarshal([]byte(call("GET", "", "", true)), &state); err != nil || state.Version != 2 || state.Address == nil || state.Address.AddressLine != "Test" {
						t.Fatalf("authorized address state: %+v (%v)", state, err)
					}
					beforeStale := repositoryVersion(rid)
					callFor(rid, "PATCH", "", address(1), http.StatusConflict)
					if !beforeStale.Equal(repositoryVersion(rid)) {
						t.Fatal("stale address request changed the repository")
					}
				} else if !beforeRead.Equal(repositoryVersion(rid)) {
					t.Fatal("denied address request changed the repository")
				}
				if _, err := repositoryRef.Update(ctx, []firestore.Update{{Path: "status", Value: "INACTIVE"}}); err != nil {
					t.Fatal(err)
				}
				inactiveVersion := repositoryVersion(rid)
				checkRepositoryReads(false)
				call("GET", "statistics", "", false)
				call("PATCH", "", address(1), false)
				if !inactiveVersion.Equal(repositoryVersion(rid)) {
					t.Fatal("rejected inactive repository requests changed the repository")
				}
				if _, err := repositoryRef.Update(ctx, []firestore.Update{{Path: "status", Value: "ACTIVE"}}); err != nil {
					t.Fatal(err)
				}
			})

			t.Run("object_mutation_matrix", func(t *testing.T) {
				if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, authorizationdomain.RoleWrite); err != nil {
					t.Fatal(err)
				}
				type change struct {
					action, field, value string
					initialSpace         string
					item                 objectcontract.Object
				}
				cases := []change{
					{action: "description", field: "description", value: "updated"},
					{action: "quantity", field: "quantity", value: "2"},
					{action: "unit", field: "unit", value: "BOX"},
					{action: "progress", field: "completedQuantity", value: "0.5"},
					{action: "assign_space", field: "spaceId", value: space.Id},
					{action: "clear_space", field: "spaceId", initialSpace: space.Id},
				}
				for i := range cases {
					item, err := objects.Create(ctx, actor, rid, "matrix-object-"+cases[i].action, objectcontract.Content{Name: "Pump", Type: objectcontract.TypeWork, Quantity: "1", Unit: "SET", SpaceID: cases[i].initialSpace})
					if err != nil {
						t.Fatal(err)
					}
					cases[i].item = item
				}
				if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, tc.role); err != nil {
					t.Fatal(err)
				}
				canWrite := tc.role == "write" || tc.role == "maintain" || tc.role == "admin"
				for _, operation := range cases {
					t.Run(operation.action, func(t *testing.T) {
						ref := repositoryRef.Collection("objects").Doc(operation.item.ID)
						foreign := client.Collection("channels").Doc(channel).Collection("repositories").Doc(otherRepo).Collection("objects").Doc(foreignObject.ID)
						nonAuthor := repositoryRef.Collection("objects").Doc(object.ID)
						payload := func(version int64, value string) string {
							fields := map[string]any{"name": "Pump", "type": objectcontract.TypeWork, "quantity": "1", "unit": "SET", "description": "", "expectedVersion": version}
							fields[operation.field] = value
							data, err := json.Marshal(fields)
							if err != nil {
								t.Fatal(err)
							}
							return string(data)
						}
						body := func(version int64) string { return payload(version, operation.value) }
						snapshot := func() map[string]time.Time {
							t.Helper()
							result := map[string]time.Time{}
							for _, doc := range []*firestore.DocumentRef{ref, foreign, nonAuthor} {
								value, err := doc.Get(ctx)
								if err != nil {
									t.Fatal(err)
								}
								result[doc.Path] = value.UpdateTime
								rows, err := doc.Collection("changes").Documents(ctx).GetAll()
								if err != nil {
									t.Fatal(err)
								}
								for _, row := range rows {
									result[row.Ref.Path] = row.UpdateTime
								}
							}
							if operation.field == "spaceId" {
								for _, spaceRef := range []*firestore.DocumentRef{repositoryRef.Collection("spaces").Doc(space.Id), foreign.Parent.Parent.Collection("spaces").Doc(foreignSpace.Id)} {
									doc, err := spaceRef.Get(ctx)
									if err != nil {
										t.Fatal(err)
									}
									result[doc.Ref.Path] = doc.UpdateTime
								}
							}
							rows, err := client.Collection("channels").Doc(channel).Collection("objectQuantityOutbox").Documents(ctx).GetAll()
							if err != nil {
								t.Fatal(err)
							}
							for _, row := range rows {
								result[row.Ref.Path] = row.UpdateTime
							}
							return result
						}
						before := snapshot()
						callFor(otherRepo, "PATCH", "objects/"+foreignObject.ID, body(1), http.StatusNotFound)
						callFor(rid, "PATCH", "objects/"+foreignObject.ID, body(1), http.StatusNotFound)
						nonAuthorCode := http.StatusNotFound
						if canWrite {
							nonAuthorCode = http.StatusForbidden
						}
						callFor(rid, "PATCH", "objects/"+object.ID, body(1), nonAuthorCode)
						if !reflect.DeepEqual(before, snapshot()) {
							t.Fatal("foreign or non-creator request changed object data, revisions or outbox")
						}
						path := "objects/" + operation.item.ID
						call("PATCH", path, body(1), canWrite)
						version := int64(1)
						if canWrite {
							version++
							doc, err := ref.Get(ctx)
							if err != nil {
								t.Fatalf("authorized update failed: %v", err)
							}
							value, _ := doc.Data()[operation.field].(string)
							if value != operation.value || doc.Data()["version"] != version {
								t.Fatalf("authorized %s saved %q with version %v", operation.action, value, doc.Data()["version"])
							}
							if _, err := ref.Collection("changes").Doc("2").Get(ctx); err != nil {
								t.Fatal(err)
							}
							added := 1
							if operation.action == "quantity" {
								added++
							}
							if len(snapshot()) != len(before)+added {
								t.Fatal("edit wrote an unexpected revision or quantity event")
							}
						} else if !reflect.DeepEqual(before, snapshot()) {
							t.Fatal("denied creator request changed object data, revisions or outbox")
						}
						afterUpdate := snapshot()
						if canWrite {
							callFor(rid, "PATCH", path, body(1), http.StatusConflict)
							if operation.action == "progress" {
								callFor(rid, "PATCH", path, payload(version, "2"), http.StatusBadRequest)
							}
							if operation.field == "spaceId" {
								callFor(rid, "PATCH", path, payload(version, foreignSpace.Id), http.StatusBadRequest)
							}
						}
						if _, err := repositoryRef.Update(ctx, []firestore.Update{{Path: "status", Value: "INACTIVE"}}); err != nil {
							t.Fatal(err)
						}
						call("PATCH", path, body(version), false)
						if _, err := repositoryRef.Update(ctx, []firestore.Update{{Path: "status", Value: "ACTIVE"}}); err != nil {
							t.Fatal(err)
						}
						if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, ""); err != nil {
							t.Fatal(err)
						}
						call("PATCH", path, body(1), false)
						call("PATCH", path, body(version), false)
						if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, tc.role); err != nil {
							t.Fatal(err)
						}
						if !reflect.DeepEqual(afterUpdate, snapshot()) {
							t.Fatal("stale, inactive or revoked request changed object data, revisions or outbox")
						}
					})
				}
			})
			call("POST", "labels", `{"name":"new"}`, tc.moderate)
			call("PATCH", "labels/"+label.ID, `{"name":"changed","expectedName":"original"}`, tc.moderate)
			call("POST", "milestones", `{"title":"new","body":"","dueDate":""}`, tc.moderate)
			call("PATCH", "milestones/"+mile.ID, `{"title":"changed","body":"","dueDate":"","state":"open","expectedVersion":1}`, tc.moderate)
			for _, state := range []string{"completed", "open"} {
				before, err := miles.Get(ctx, owner, rid, mile.ID)
				if err != nil {
					t.Fatal(err)
				}
				patch := fmt.Sprintf(`{"title":%q,"body":"","dueDate":"","state":%q,"expectedVersion":%d}`, before.Title, state, before.Version)
				call("PATCH", "milestones/"+mile.ID, patch, tc.moderate)
				after, err := miles.Get(ctx, owner, rid, mile.ID)
				if err != nil {
					t.Fatal(err)
				}
				if tc.moderate {
					if after.State != state || after.Version != before.Version+1 {
						t.Fatalf("unexpected milestone transition: %+v", after)
					}
				} else {
					if !reflect.DeepEqual(before, after) {
						t.Fatal("denial changed milestone")
					}
					_, err = miles.Update(ctx, owner, rid, mile.ID, milestone.Update{Content: milestone.Content{Title: before.Title}, State: state, ExpectedVersion: before.Version})
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, colleague, authorizationdomain.RoleWrite); err != nil {
				t.Fatal(err)
			}
			assignmentBody := func(targets []string, version int64) string {
				values, _ := json.Marshal(targets)
				return fmt.Sprintf(`{"title":"original","body":"","state":"open","expectedVersion":%d,"assigneeIds":%s}`, version, values)
			}
			getIssue := func() issuecontract.Issue {
				t.Helper()
				value, err := issues.Get(ctx, owner, rid, issue.ID)
				if err != nil {
					t.Fatal(err)
				}
				return value
			}
			assignPath := "issues/" + issue.ID
			for _, targets := range [][]string{{owner}, {colleague}, {}} {
				before := getIssue()
				call("PATCH", assignPath, assignmentBody(targets, before.Version), tc.triage)
				after := getIssue()
				if tc.triage {
					if !slices.Equal(after.AssigneeIDs, targets) || after.Version != before.Version+1 || after.CreatorID != owner {
						t.Fatalf("incorrect assignment: %+v", after)
					}
				} else {
					if !reflect.DeepEqual(before, after) {
						t.Fatal("denied assignment changed issue")
					}
					// Exercise the next transition from the same starting state for every role.
					_, err := issues.Update(ctx, owner, rid, issue.ID, issuecontract.Update{Content: issuecontract.Content{Title: "original"}, State: "open", ExpectedVersion: before.Version, AssigneeIDs: &targets})
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			// Exercise independent classification and lifecycle transitions against the same actor.
			reasonDone, reasonDeclined, empty := "completed", "not_planned", ""
			labelsOn, labelsOff := []string{label.ID}, []string{}
			nextMilestone, err := miles.Create(ctx, owner, rid, "create-next-milestone", milestone.Content{Title: "second"})
			if err != nil {
				t.Fatal(err)
			}
			for _, change := range []struct {
				state             string
				reason, milestone *string
				labels            *[]string
			}{
				{state: "open", labels: &labelsOn}, {state: "open", labels: &labelsOff},
				{state: "open", milestone: &mile.ID}, {state: "open", milestone: &nextMilestone.ID}, {state: "open", milestone: &empty},
				{state: "closed", reason: &reasonDone}, {state: "closed", reason: &reasonDeclined}, {state: "open"},
			} {
				before := getIssue()
				payload := map[string]any{"title": "original", "body": "", "state": change.state, "expectedVersion": before.Version}
				if change.reason != nil {
					payload["closeReason"] = *change.reason
				}
				if change.labels != nil {
					payload["labelIds"] = *change.labels
				}
				if change.milestone != nil {
					if *change.milestone == "" {
						payload["milestoneId"] = nil
					} else {
						payload["milestoneId"] = *change.milestone
					}
				}
				body, err := json.Marshal(payload)
				if err != nil {
					t.Fatal(err)
				}
				if tc.role == authorizationdomain.RoleTriage && (change.labels != nil || change.milestone != nil) {
					if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, ""); err != nil {
						t.Fatal(err)
					}
					call("PATCH", assignPath, string(body), false)
					if !reflect.DeepEqual(before, getIssue()) {
						t.Fatal("revoked classification changed issue")
					}
					if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, tc.role); err != nil {
						t.Fatal(err)
					}
				}
				call("PATCH", assignPath, string(body), tc.triage)
				after := getIssue()
				if !tc.triage {
					if !reflect.DeepEqual(before, after) {
						t.Fatal("denied classification or lifecycle change modified issue")
					}
					_, err := issues.Update(ctx, owner, rid, issue.ID, issuecontract.Update{Content: issuecontract.Content{Title: "original"}, State: change.state, CloseReason: change.reason, MilestoneID: change.milestone, LabelIDs: change.labels, ExpectedVersion: before.Version})
					if err != nil {
						t.Fatal(err)
					}
				} else if after.Version != before.Version+1 || after.State != change.state || change.reason != nil && after.CloseReason != *change.reason || change.milestone != nil && after.MilestoneID != *change.milestone || change.labels != nil && !slices.Equal(after.LabelIDs, *change.labels) {
					t.Fatalf("unexpected issue after %s: %+v", body, after)
				}
			}
			if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, colleague, ""); err != nil {
				t.Fatal(err)
			}
			before := getIssue()
			call("PATCH", assignPath, assignmentBody([]string{colleague}, before.Version), false)
			if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, rid, actor, ""); err != nil {
				t.Fatal(err)
			}
			scope, err := store.ContentScope(ctx, owner, rid)
			if err != nil {
				t.Fatal(err)
			}
			staleScope := func(context.Context, string, string) (repository.ContentScope, error) { return scope, nil }
			issueStore := newIssuesForScope(labels, goals, store, staleScope)
			topicStore := newDiscussionsForScope(labels, store, staleScope)
			if page, err := newObjectsForScope(store, staleScope).GetTemplate(ctx, actor, rid, tmpl.ID); !errors.Is(err, objectcontract.ErrNotFound) || page.ID != "" {
				t.Fatal("revoked template detail", err)
			}
			repositoryBeforeRevokedRead, err := repositoryRef.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			checkRepositoryReads(false)
			call("PATCH", "", `{"address":{"countryCode":"TW","postalCode":"100","addressLine":"Revoked"},"expectedVersion":2}`, false)
			for _, path := range []string{"", "statistics", "objects", "objects?parentId=" + object.ID, "objects/" + object.ID, "object-templates", "object-templates/" + tmpl.ID, "object-quantity-changes"} {
				call("GET", path, "", false)
			}
			repositoryAfterRevokedRead, err := repositoryRef.Get(ctx)
			if err != nil || !repositoryBeforeRevokedRead.UpdateTime.Equal(repositoryAfterRevokedRead.UpdateTime) {
				t.Fatalf("revoked repository requests rewrote state: %v", err)
			}
			beforeReplay := contentSnapshot()
			if row, err := issueStore.Get(ctx, actor, rid, issue.ID); !errors.Is(err, issuecontract.ErrNotFound) || row.ID != "" {
				t.Fatal("revoked issue detail", err)
			}
			if page, err := issueStore.List(ctx, actor, rid, issuecontract.Filter{}); !errors.Is(err, issuecontract.ErrNotFound) || len(page.Items) != 0 {
				t.Fatal("revoked issue list", err)
			}
			if row, err := topicStore.Get(ctx, actor, rid, topic.ID); !errors.Is(err, discussion.ErrNotFound) || row.ID != "" {
				t.Fatal("revoked discussion detail", err)
			}
			if page, err := topicStore.List(ctx, actor, rid, discussion.Filter{}); !errors.Is(err, discussion.ErrNotFound) || len(page.Items) != 0 {
				t.Fatal("revoked discussion list", err)
			}
			if page, err := topicStore.ListComments(ctx, actor, rid, topic.ID, ""); !errors.Is(err, discussion.ErrNotFound) || len(page.Items) != 0 {
				t.Fatal("revoked comments list", err)
			}
			keyFor := func(path string) string { return "role-matrix-create-" + firestorekey.Digest([]byte(path))[:16] }
			if _, err := issueStore.Create(ctx, actor, rid, keyFor("issues"), issuecontract.Content{Title: "actor issue"}); !errors.Is(err, issuecontract.ErrNotFound) {
				t.Fatal("revoked issue creation", err)
			}
			if _, err := topicStore.Create(ctx, actor, rid, keyFor("discussions"), discussion.Content{Title: "actor discussion"}); !errors.Is(err, discussion.ErrNotFound) {
				t.Fatal("revoked discussion creation", err)
			}
			if _, err := topicStore.CreateComment(ctx, actor, rid, topic.ID, keyFor("discussions/"+topic.ID+"/comments"), "actor comment"); !errors.Is(err, discussion.ErrNotFound) {
				t.Fatal("revoked comment creation", err)
			}
			for _, create := range creates {
				call("POST", create.path, create.body, false)
			}
			if !reflect.DeepEqual(beforeReplay, contentSnapshot()) {
				t.Fatal("revoked creation replay changed resources, numbering or receipts")
			}
			for _, path := range []string{"issues", "discussions", "discussions/" + topic.ID, "discussions/" + topic.ID + "/comments"} {
				call("GET", path, "", false)
			}
			call("PATCH", assignPath, assignmentBody([]string{owner}, before.Version), false)
			call("GET", assignPath, "", false)
			if !reflect.DeepEqual(before, getIssue()) {
				t.Fatal("revoked actor or target changed issue")
			}
			current, err := miles.Get(ctx, owner, rid, mile.ID)
			if err != nil || (current.Title == "changed") != tc.moderate {
				t.Fatalf("persisted milestone: %+v %v", current, err)
			}
		})
	}
}

func TestOrganizationOwnerRepositoryListAfterTransfer(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-repository-transfer")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	root := client.Collection("channels").NewDoc()
	const previous = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const successor = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const org = "11111111-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	seedRepositoryTestAccounts(t, client, previous, successor)
	state := root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", org))
	err = client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := tx.Create(root.Collection("organizations").Doc(org), map[string]any{"disabled": false}); err != nil {
			return err
		}
		for _, user := range []string{previous, successor} {
			if err := membershipdb.OpenOrganization(tx, root, org, user); err != nil {
				return err
			}
		}
		return tx.Create(state, map[string]any{"ownerUserIds": []string{previous}, "membershipOwnerVersion": 1})
	})
	if err != nil {
		t.Fatal(err)
	}
	members := newMembershipStore(client, root.ID)
	owners := orgcomposition.New(client, root.ID, orgcomposition.Dependencies{ParentIDs: membershipdb.ParentIDs, OrganizationMember: members.OrganizationMember})
	store, err := newRepositories(true, func() (*firestore.Client, error) { return client, nil }, root.ID, owners, nil)
	if err != nil {
		t.Fatal(err)
	}
	var expected []string
	for i := 1; i <= 11; i++ {
		id := fmt.Sprintf("%032x", i)
		if err := store.CreateRepository(ctx, previous, id, "transfer", "ORGANIZATION", org, "fixture-"+id); err != nil {
			t.Fatal(err)
		}
		expected = append(expected, id)
	}
	check := func(user, filter string, want []string) {
		t.Helper()
		var got []string
		cursor := ""
		mux := http.NewServeMux()
		repocomposition.Register(mux, store.Repositories, repositoryTestActor(user))
		for pages := 0; ; pages++ {
			if pages > 2 {
				t.Fatal("cursor did not advance")
			}
			values := url.Values{"cursor": {cursor}}
			if filter != "" {
				values.Set("ownerId", filter)
			}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/repositories?"+values.Encode(), nil)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, req)
			var page publicapi.RepositoryPage
			if err := json.Unmarshal(response.Body.Bytes(), &page); response.Code != http.StatusOK || err != nil {
				t.Fatalf("list: %d %s (%v)", response.Code, response.Body, err)
			}
			for _, r := range page.Items {
				got = append(got, r.Id)
			}
			cursor = page.NextCursor
			if cursor == "" {
				break
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("list %s filter %s = %v, want %v", user, filter, got, want)
		}
	}
	check(previous, "", expected)
	check(successor, org, nil)
	if _, err = state.Update(ctx, []firestore.Update{{Path: "ownerUserIds", Value: []string{successor}}, {Path: "membershipOwnerVersion", Value: 2}}); err != nil {
		t.Fatal(err)
	}
	check(previous, "", nil)
	check(successor, "", expected)
	check(successor, org, expected)
	mux := http.NewServeMux()
	repocomposition.Register(mux, store.Repositories, repositoryTestActor(successor))
	for _, tc := range []struct {
		ownerID string
		status  int
	}{
		{org, http.StatusOK},
		{"U" + strings.Repeat("a", 32), http.StatusBadRequest},
		{"C" + strings.Repeat("a", 32), http.StatusBadRequest},
	} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/repositories?ownerId="+tc.ownerID, nil))
		if response.Code != tc.status {
			t.Fatalf("HTTP owner filter %q: got %d, want %d (%s)", tc.ownerID, response.Code, tc.status, response.Body)
		}
		if tc.status == http.StatusOK && !strings.Contains(response.Body.String(), expected[0]) {
			t.Fatalf("HTTP owner filter omitted an authorized repository: %s", response.Body)
		}
	}
}

func TestRepositoryCreationOwnershipMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-repository-creation")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	root := client.Collection("channels").NewDoc()
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const successor = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const foreign = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	seedRepositoryTestAccounts(t, client, owner, successor, foreign)
	members := newMembershipStore(client, root.ID)
	owners := orgcomposition.New(client, root.ID, orgcomposition.Dependencies{
		ParentIDs: membershipdb.ParentIDs, OrganizationMember: members.OrganizationMember, OpenOrganization: membershipdb.OpenOrganization,
	})
	org, err := owners.Create(ctx, owner, "Primary")
	if err != nil {
		t.Fatal(err)
	}
	other, err := owners.Create(ctx, foreign, "Foreign")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return membershipdb.OpenOrganization(tx, root, org, successor)
	}); err != nil {
		t.Fatal(err)
	}
	store, err := newRepositories(true, func() (*firestore.Client, error) { return client, nil }, root.ID, owners, nil)
	if err != nil {
		t.Fatal(err)
	}
	reqMuxes := map[string]*http.ServeMux{}
	for _, user := range []string{owner, successor, foreign} {
		mux := http.NewServeMux()
		repocomposition.Register(mux, store.Repositories, repositoryTestActor(user))
		reqMuxes[user] = mux
	}
	put := func(t *testing.T, actor, id, name, ownerType, ownerID string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, "/api/v1/repositories/"+id, strings.NewReader(
			fmt.Sprintf(`{"name":%q,"ownerType":%q,"ownerId":%q,"slug":%q}`, name, ownerType, ownerID, "fixture-"+id),
		))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		reqMuxes[actor].ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("create as %s: got %d want %d: %s", actor, rec.Code, want, rec.Body)
		}
	}
	send := func(actor, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		reqMuxes[actor].ServeHTTP(rec, req)
		return rec
	}
	snapshot := func(t *testing.T) map[string]time.Time {
		t.Helper()
		state := map[string]time.Time{}
		collections := []*firestore.CollectionRef{root.Collection("repositories"), root.Collection("repositorySlugs")}
		for _, actor := range []string{owner, successor, foreign} {
			candidate := root.Collection("repositoryUsers").Doc(firestorekey.Digest([]byte(actor))).Collection("repositories")
			collections = append(collections, candidate)
		}
		for _, coll := range collections {
			docs, err := coll.Documents(ctx).GetAll()
			if err != nil {
				t.Fatal(err)
			}
			for _, doc := range docs {
				state[doc.Ref.Path] = doc.UpdateTime
				if coll.ID == "repositories" && coll.Path == collections[0].Path {
					changes, err := doc.Ref.Collection("changes").Documents(ctx).GetAll()
					if err != nil {
						t.Fatal(err)
					}
					for _, change := range changes {
						state[change.Ref.Path] = change.UpdateTime
					}
				}
			}
		}
		return state
	}
	rejectOrReplay := func(t *testing.T, actor, id, name, kind, ownerID string, want int) {
		t.Helper()
		before := snapshot(t)
		put(t, actor, id, name, kind, ownerID, want)
		if !reflect.DeepEqual(before, snapshot(t)) {
			t.Fatal("replayed or rejected request changed repositories, audit records or owner candidates")
		}
	}
	const label = "new repository"
	for i, tc := range []struct {
		name, kind, ownerID, foreignOwnerID string
		nonOwner                            string
	}{
		{"personal", "USER", owner, foreign, foreign},
		{"organization", "ORGANIZATION", org, other, successor},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := fmt.Sprintf("%032x", 100+i)
			foreignID := fmt.Sprintf("%032x", 300+i)
			rejectOrReplay(t, owner, foreignID, label, tc.kind, tc.foreignOwnerID, http.StatusNotFound)
			rejectOrReplay(t, tc.nonOwner, id, label, tc.kind, tc.ownerID, http.StatusNotFound)
			before := snapshot(t)
			put(t, owner, id, label, tc.kind, tc.ownerID, http.StatusNoContent)
			doc, err := root.Collection("repositories").Doc(id).Get(ctx)
			if err != nil || doc.Data()["ownerId"] != tc.ownerID || doc.Data()["ownerType"] != tc.kind || doc.Data()["status"] != "ACTIVE" || doc.Data()["slug"] != "fixture-"+id || len(snapshot(t)) != len(before)+4 {
				t.Fatalf("successful creation did not commit the repository, audit record, candidate index and name claim: %v", err)
			}
			rejectOrReplay(t, owner, id, label, tc.kind, tc.ownerID, http.StatusNoContent)
			rejectOrReplay(t, owner, id, "another name", tc.kind, tc.ownerID, http.StatusConflict)
			rejectOrReplay(t, tc.nonOwner, id, label, tc.kind, tc.ownerID, http.StatusNotFound)
		})
	}
	t.Run("owner namespace", func(t *testing.T) {
		const slug = "project-files"
		body := fmt.Sprintf(`{"name":"工程庫","ownerType":"ORGANIZATION","ownerId":%q,"slug":%q}`, org, slug)
		base := "/api/v1/repositories/"
		path := func(kind, tenant string) string {
			return "/api/v1/owners/" + strings.ToLower(kind) + "/" + tenant + "/repositories/" + slug
		}
		before := snapshot(t)
		withoutSlug := fmt.Sprintf(`{"name":"工程庫","ownerType":"ORGANIZATION","ownerId":%q}`, org)
		if got := send(owner, http.MethodPut, base+fmt.Sprintf("%032x", 500), withoutSlug); got.Code != http.StatusBadRequest {
			t.Fatalf("missing slug: %d %s", got.Code, got.Body)
		}
		for _, invalid := range []string{`null`, `""`, `"Bad"`, `"double--dash"`, `"has/slash"`, fmt.Sprintf("%q", strings.Repeat("a", 64))} {
			malformed := strings.Replace(body, fmt.Sprintf("%q", slug), invalid, 1)
			if got := send(owner, http.MethodPut, base+fmt.Sprintf("%032x", 500), malformed); got.Code != 400 {
				t.Fatalf("slug %s: %d %s", invalid, got.Code, got.Body)
			}
		}
		if got := send(successor, http.MethodPut, base+fmt.Sprintf("%032x", 500), body); got.Code != 404 {
			t.Fatalf("non-owner creation: %d %s", got.Code, got.Body)
		}
		if !reflect.DeepEqual(before, snapshot(t)) {
			t.Fatal("rejected requests changed persisted state")
		}

		type creation struct {
			path     string
			response *httptest.ResponseRecorder
		}
		results := make(chan creation, 2)
		start := make(chan struct{})
		for _, n := range []int{500, 501} {
			go func() {
				target := base + fmt.Sprintf("%032x", n)
				<-start
				results <- creation{path: target, response: send(owner, http.MethodPut, target, body)}
			}()
		}
		close(start)
		statuses := map[int]int{}
		winner := ""
		for range 2 {
			got := <-results
			statuses[got.response.Code]++
			switch got.response.Code {
			case 204:
				winner = got.path
			case 409:
				if !strings.Contains(got.response.Body.String(), "repository_slug_taken") {
					t.Fatalf("unexpected conflict: %s", got.response.Body)
				}
			default:
				t.Fatalf("concurrent creation: %d %s", got.response.Code, got.response.Body)
			}
		}
		if statuses[204] != 1 || statuses[409] != 1 || len(snapshot(t)) != len(before)+4 {
			t.Fatalf("want one repository, slug claim, audit record and owner candidate, got %v", statuses)
		}
		before = snapshot(t)
		if got := send(owner, http.MethodPut, winner, body); got.Code != 204 {
			t.Fatalf("retry: %d %s", got.Code, got.Body)
		}
		if got := send(owner, http.MethodPut, winner, strings.Replace(body, slug, "different-slug", 1)); got.Code != 409 {
			t.Fatalf("changed retry: %d %s", got.Code, got.Body)
		}
		if !reflect.DeepEqual(before, snapshot(t)) {
			t.Fatal("idempotent and changed retries must leave persisted state unchanged")
		}
		got := send(owner, http.MethodGet, path("ORGANIZATION", org), "")
		var resolved struct{ ID string }
		if got.Code != 200 || got.Header().Get("Cache-Control") != "no-store" ||
			json.Unmarshal(got.Body.Bytes(), &resolved) != nil ||
			resolved.ID != strings.TrimPrefix(winner, base) {
			t.Fatalf("resolve winner: %d %s", got.Code, got.Body)
		}
		denied := send(successor, http.MethodGet, path("ORGANIZATION", org), "")
		missing := send(successor, http.MethodGet, path("ORGANIZATION", other), "")
		if denied.Code != 404 || missing.Code != 404 || denied.Body.String() != missing.Body.String() {
			t.Fatalf("private namespace leaked existence: denied=%d %s missing=%d %s", denied.Code, denied.Body, missing.Code, missing.Body)
		}
		if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, resolved.ID, successor, "read"); err != nil {
			t.Fatal(err)
		}
		if got := send(successor, http.MethodGet, path("organization", org), ""); got.Code != 200 {
			t.Fatalf("granted reader: %d %s", got.Code, got.Body)
		}
		if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, resolved.ID, successor, ""); err != nil {
			t.Fatal(err)
		}
		if got := send(successor, http.MethodGet, path("organization", org), ""); got.Code != 404 || got.Body.String() != missing.Body.String() {
			t.Fatalf("revoked reader: %d %s", got.Code, got.Body)
		}
		personal := fmt.Sprintf(`{"name":"Project files","ownerType":"USER","ownerId":%q,"slug":%q}`, owner, slug)
		otherID := fmt.Sprintf("%032x", 502)
		if got := send(owner, http.MethodPut, base+otherID, personal); got.Code != 204 {
			t.Fatalf("same slug under another owner: %d %s", got.Code, got.Body)
		}
		got = send(owner, http.MethodGet, path("USER", owner), "")
		if got.Code != 200 || json.Unmarshal(got.Body.Bytes(), &resolved) != nil || resolved.ID != otherID {
			t.Fatalf("resolve personal namespace: %d %s", got.Code, got.Body)
		}

		labels, milestones := newRepositoryContentStores(store)
		issues := newIssues(labels, milestones, store)
		issueA, err := issues.Create(ctx, owner, strings.TrimPrefix(winner, base), "resource-location-test-a", issuecontract.Content{Title: "Organization location"})
		if err != nil {
			t.Fatal(err)
		}
		issueB, err := issues.Create(ctx, owner, otherID, "resource-location-test-b", issuecontract.Content{Title: "Personal location"})
		if err != nil || issueA.Number != issueB.Number {
			t.Fatalf("expected sources with the same repository-local number: %+v %+v %v", issueA, issueB, err)
		}
		const renamed, renamedTitle = "renamed-project", "Renamed project"
		renamePath := winner + "/name"
		renameBody := fmt.Sprintf(`{"name":%q,"slug":%q,"expectedVersion":1}`, renamedTitle, renamed)
		before = snapshot(t)
		if got := send(successor, http.MethodPatch, renamePath, renameBody); got.Code != 404 {
			t.Fatalf("rename without authority: %d %s", got.Code, got.Body)
		}
		if !reflect.DeepEqual(before, snapshot(t)) {
			t.Fatal("denied rename changed persisted state")
		}
		if got := send(owner, http.MethodPatch, renamePath, renameBody); got.Code != 200 {
			t.Fatalf("versioned rename: %d %s", got.Code, got.Body)
		}
		stable := snapshot(t)
		if got := send(owner, http.MethodPatch, renamePath, renameBody); got.Code != 200 {
			t.Fatalf("lost-response rename retry: %d %s", got.Code, got.Body)
		}
		if got := send(owner, http.MethodPatch, renamePath, strings.Replace(renameBody, renamed, "other-name", 1)); got.Code != 409 {
			t.Fatalf("stale rename: %d %s", got.Code, got.Body)
		}
		if !reflect.DeepEqual(stable, snapshot(t)) {
			t.Fatal("rename retry or stale request changed persisted state")
		}
		if got := send(owner, http.MethodPut, base+fmt.Sprintf("%032x", 503), body); got.Code != 409 {
			t.Fatalf("old alias was not reserved: %d %s", got.Code, got.Body)
		}
		issuePath := func(namespace string, number int64) string {
			return fmt.Sprintf("%s/issues/%d", namespace, number)
		}
		alias := issuePath(path("organization", org), issueA.Number)
		assertResolved := func(address string, expected issuecontract.Issue, canonical string) {
			t.Helper()
			got := send(owner, http.MethodGet, address, "")
			var value publicapi.ResolvedRepositoryResource
			if got.Code != 200 || json.Unmarshal(got.Body.Bytes(), &value) != nil ||
				value.Id != expected.ID || value.RepositoryId != expected.RepositoryID || value.CanonicalUrl != canonical ||
				got.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("resolve %s: %d %s", address, got.Code, got.Body)
			}
		}
		assertResolved(alias, issueA, fmt.Sprintf("/o/%s/%s/issues/%d", org, renamed, issueA.Number))
		assertResolved(issuePath(path("user", owner), issueB.Number), issueB,
			fmt.Sprintf("/u/%s/%s/issues/%d", owner, slug, issueB.Number))
		noSource := send(owner, http.MethodGet, issuePath(path("user", owner), issueB.Number+200), "")
		unauthorized := send(successor, http.MethodGet, alias, "")
		wrongKind := send(owner, http.MethodGet, strings.Replace(alias, "/issues/", "/discussions/", 1), "")
		if noSource.Code != 404 || unauthorized.Code != 404 || wrongKind.Code != 404 ||
			noSource.Body.String() != unauthorized.Body.String() || noSource.Body.String() != wrongKind.Body.String() {
			t.Fatal("numbered resolution disclosed an inaccessible identifier")
		}

		discussionItem, err := newDiscussions(labels, store).Create(ctx, owner, issueA.RepositoryID, "resource-location-discussion", discussion.Content{Title: "Discussion location"})
		if err != nil {
			t.Fatal(err)
		}
		got = send(owner, http.MethodGet, fmt.Sprintf("%s/discussions/%d", path("organization", org), discussionItem.Number), "")
		var located publicapi.ResolvedRepositoryResource
		if got.Code != 200 || json.Unmarshal(got.Body.Bytes(), &located) != nil ||
			located.Id != discussionItem.ID || located.RepositoryId != discussionItem.RepositoryID {
			t.Fatalf("resolve discussion: %d %s", got.Code, got.Body)
		}

		if out := os.Getenv("MINIAPP_BROWSER_EXPORT"); out != "" {
			t.Run("browser deep link", func(t *testing.T) {
				t.Setenv("FRONTEND_DIR", out)
				mux := reqMuxes[owner]
				issuecomposition.Register(mux, issues, repositoryTestActor(owner))
				mux.HandleFunc("GET /api/v1/miniapp/config", func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"liffId":"fixture"}`))
				})
				mux.HandleFunc("POST /api/v1/session", func(w http.ResponseWriter, _ *http.Request) {
					http.SetCookie(w, &http.Cookie{Name: "__Host-session", Value: "browser-fixture", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
					w.Header().Set("Content-Type", "application/json")
					_, _ = fmt.Fprintf(w, `{"user":{"userId":%q,"displayName":"Fixture"},"csrfToken":%q,"expiresAt":%q}`,
						owner, strings.Repeat("c", 43), time.Now().UTC().Add(time.Hour).Format(time.RFC3339))
				})
				if err := browser.Register(mux); err != nil {
					t.Fatal(err)
				}
				server := httptest.NewTLSServer(mux)
				defer server.Close()
				canonical := fmt.Sprintf("/o/%s/%s/issues/%d", org, renamed, issueA.Number)
				old := fmt.Sprintf("/o/%s/%s/issues/%d", org, slug, issueA.Number)
				cmd := exec.CommandContext(t.Context(), "python3", "testdata/repository_location_browser.py", server.URL, old, canonical, issueA.Title, renamedTitle)
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v\n%s", err, output)
				}
			})
		}

		// A surviving number record must not expose a removed source.
		if _, err := root.Collection("repositories").Doc(issueA.RepositoryID).Collection("issues").Doc(issueA.ID).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		if got := send(owner, http.MethodGet, alias, ""); got.Code != 404 || got.Body.String() != noSource.Body.String() {
			t.Fatalf("missing source disclosed stale location: %d %s", got.Code, got.Body)
		}

	})
	orgRef := root.Collection("organizations").Doc(org)
	if _, err := orgRef.Update(ctx, []firestore.Update{{Path: "disabled", Value: true}}); err != nil {
		t.Fatal(err)
	}
	rejectOrReplay(t, owner, fmt.Sprintf("%032x", 201), label, "ORGANIZATION", org, http.StatusNotFound)
	rejectOrReplay(t, owner, fmt.Sprintf("%032x", 101), label, "ORGANIZATION", org, http.StatusNotFound)
	if _, err := orgRef.Update(ctx, []firestore.Update{{Path: "disabled", Value: false}}); err != nil {
		t.Fatal(err)
	}
	state := root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", org))
	if _, err := state.Update(ctx, []firestore.Update{{Path: "ownerUserIds", Value: []string{successor}}, {Path: "membershipOwnerVersion", Value: 2}}); err != nil {
		t.Fatal(err)
	}
	rejectOrReplay(t, owner, fmt.Sprintf("%032x", 201), label, "ORGANIZATION", org, http.StatusNotFound)
	rejectOrReplay(t, owner, fmt.Sprintf("%032x", 101), label, "ORGANIZATION", org, http.StatusNotFound)
	put(t, successor, fmt.Sprintf("%032x", 201), label, "ORGANIZATION", org, http.StatusNoContent)
}

func TestRepositoryBindingHTTPAuthorizationMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-repository-binding-matrix")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	root := client.Collection("channels").NewDoc()
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const delegate = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const outsider = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	const org = "11111111-1111-4111-8111-111111111111"
	repoID, foreignID := strings.Repeat("a", 32), strings.Repeat("b", 32)
	group, foreignGroup := "C"+strings.Repeat("c", 32), "C"+strings.Repeat("d", 32)
	isMember := true
	repos := repocomposition.New(client, root.ID, repocomposition.Dependencies{
		ConsumeBinding: authorizationdb.ConsumeBinding,
		FormalOwners: func(_ *firestore.Transaction, _ *firestore.DocumentRef, id string) ([]string, error) {
			if id == org {
				return []string{owner}, nil
			}
			return nil, nil
		},
		VerifyGroupMember: func(_ context.Context, groupID, _ string) (bool, error) {
			return isMember && (groupID == group || groupID == foreignGroup), nil
		},
	})
	if err := repos.CreateRepository(ctx, owner, repoID, "Primary", "ORGANIZATION", org, "fixture-"+repoID); err != nil {
		t.Fatal(err)
	}
	if err := repos.CreateRepository(ctx, outsider, foreignID, "Private", "USER", outsider, "fixture-"+foreignID); err != nil {
		t.Fatal(err)
	}
	for g, actor := range map[string]string{group: owner, foreignGroup: outsider} {
		event := webhook.JoinEvent{Source: webhook.GroupSource{GroupId: g}, Mode: "active", Timestamp: time.Now().UnixMilli(), WebhookEventId: "join-" + g}
		fact, ok := linetransport.DecodeGroupEvent(event)
		if !ok {
			t.Fatal("expected a group observation")
		}
		if err := repos.LINEObserver().Observe(ctx, event, &fact); err != nil {
			t.Fatal(err)
		}
		if _, err := root.Collection("lineGroupSetupOperators").Doc(g).Set(ctx, map[string]any{"userId": actor}); err != nil {
			t.Fatal(err)
		}
	}
	handlers := map[string]*http.ServeMux{}
	for _, actor := range []string{owner, delegate, outsider} {
		mux := http.NewServeMux()
		repocomposition.Register(mux, repos, repositoryTestActor(actor))
		handlers[actor] = mux
	}
	call := func(t *testing.T, actor, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		handlers[actor].ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, rec.Code, want, rec.Body)
		}
		return rec.Body.String()
	}
	change := func(t *testing.T, actor, id, groupID, action, key string, want int) {
		t.Helper()
		call(t, actor, http.MethodPut, "repositories/"+id+"/line-binding",
			fmt.Sprintf(`{"action":%q,"groupId":%q,"requestId":%q}`, action, groupID, key), want)
	}
	repoRoot := root.Collection("repositories")
	snapshot := func(t *testing.T) map[string]time.Time {
		t.Helper()
		result := map[string]time.Time{}
		for _, collection := range []*firestore.CollectionRef{
			repoRoot, root.Collection("repositoryLineBindings"), root.Collection("bindingRequests"),
			repoRoot.Doc(repoID).Collection("lineBindingChanges"), repoRoot.Doc(foreignID).Collection("lineBindingChanges"),
		} {
			docs, err := collection.Documents(ctx).GetAll()
			if err != nil {
				t.Fatal(err)
			}
			for _, doc := range docs {
				result[doc.Ref.Path] = doc.UpdateTime
			}
		}
		return result
	}
	unchanged := func(t *testing.T, run func()) {
		t.Helper()
		before := snapshot(t)
		run()
		if !reflect.DeepEqual(before, snapshot(t)) {
			t.Fatal("rejected/read/replayed request changed repositories, bindings or receipts")
		}
	}
	const link = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const unlink = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	change(t, outsider, foreignID, foreignGroup, "link", link, http.StatusNoContent)
	t.Run("commit", func(t *testing.T) {
		unchanged(t, func() {
			change(t, owner, foreignID, group, "link", link, http.StatusNotFound)
			change(t, delegate, repoID, group, "link", link, http.StatusNotFound)
			isMember = false
			change(t, owner, repoID, group, "link", link, http.StatusNotFound)
			isMember = true
		})
		if _, err := repoRoot.Doc(repoID).Update(ctx, []firestore.Update{{Path: "status", Value: "INACTIVE"}}); err != nil {
			t.Fatal(err)
		}
		unchanged(t, func() { change(t, owner, repoID, group, "link", link, http.StatusNotFound) })
		if _, err := repoRoot.Doc(repoID).Update(ctx, []firestore.Update{{Path: "status", Value: "ACTIVE"}}); err != nil {
			t.Fatal(err)
		}
		before := snapshot(t)
		change(t, owner, repoID, group, "link", link, http.StatusNoContent)
		if len(snapshot(t)) != len(before)+1 {
			t.Fatal("expected one binding receipt")
		}
		unchanged(t, func() { change(t, owner, repoID, group, "link", link, http.StatusNoContent) })
	})
	t.Run("observe", func(t *testing.T) {
		const secret = "local-webhook-fixture"
		const external = "Ueeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
		webhookMux := http.NewServeMux()
		linetransport.RegisterWebhook(webhookMux, root.ID, secret, nil, linetransport.Dispatch{
			Observers: []linetransport.Observer{repos.LINEObserver()},
			ResolveAccount: func(_ context.Context, user string) (string, error) {
				if user != external {
					return "", fmt.Errorf("unexpected fixture user %q", user)
				}
				return delegate, nil
			},
		})
		at := time.Now().Add(time.Second).UnixMilli()
		deliver := func(kind, eventID, signingKey string, timestamp int64, want int) {
			t.Helper()
			body := fmt.Sprintf(`{"events":[{"type":%q,"mode":"active","timestamp":%d,"webhookEventId":%q,"source":{"type":"group","groupId":%q,"userId":%q},"joined":{"members":[]}}]}`,
				kind, timestamp, eventID, group, external)
			mac := hmac.New(sha256.New, []byte(signingKey))
			mac.Write([]byte(body))
			req := httptest.NewRequest(http.MethodPost, "/webhooks/line/"+root.ID, strings.NewReader(body))
			req.Header.Set("X-Line-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
			rec := httptest.NewRecorder()
			webhookMux.ServeHTTP(rec, req)
			if rec.Code != want {
				t.Fatalf("event %s: got %d want %d: %s", eventID, rec.Code, want, rec.Body)
			}
		}
		ref := root.Collection("repositoryUsers").Doc(firestorekey.Digest([]byte(delegate))).Collection("repositories").Doc(repoID)
		unchanged(t, func() { deliver("memberJoined", "join-rejected", "invalid", at, http.StatusUnauthorized) })
		if _, err := ref.Get(ctx); status.Code(err) != codes.NotFound {
			t.Fatal("an unauthenticated event created a candidate")
		}
		deliver("memberJoined", "join-verified", secret, at, http.StatusOK)
		candidate, err := ref.Get(ctx)
		if err != nil || candidate.Data()["repositoryId"] != repoID {
			t.Fatalf("signed join did not record the candidate: %v", err)
		}
		unchanged(t, func() {
			deliver("memberJoined", "join-verified", secret, at, http.StatusOK)
			deliver("leave", "out-of-order", secret, at-1, http.StatusOK)
			call(t, delegate, http.MethodGet, "repositories/"+repoID, "", http.StatusNotFound)
			call(t, delegate, http.MethodGet, "groups/"+group+"/repository", "", http.StatusNotFound)
			call(t, owner, http.MethodGet, "groups/"+group+"/repository", "", http.StatusOK)
		})
		if doc, err := ref.Get(ctx); err != nil || !doc.UpdateTime.Equal(candidate.UpdateTime) {
			t.Fatal("duplicate or older event rewrote the candidate", err)
		}
	})
	for _, role := range []authorizationdomain.RepositoryRole{"read", "triage", "moderate", "write", "maintain", "admin", ""} {
		t.Run("read-"+string(role), func(t *testing.T) {
			if err := repocomposition.SeedTestCollaboration(t, ctx, client, root.ID, repoID, delegate, role); err != nil {
				t.Fatal(err)
			}
			unchanged(t, func() {
				bindingStatus, groupStatus := http.StatusNotFound, http.StatusNotFound
				if role == authorizationdomain.RoleAdmin {
					bindingStatus = http.StatusOK
				}
				if role != "" {
					groupStatus = http.StatusOK
				}
				binding := call(t, delegate, http.MethodGet, "repositories/"+repoID+"/line-binding", "", bindingStatus)
				if strings.Contains(binding, group) != (bindingStatus == http.StatusOK) {
					t.Fatal("binding disclosure did not match repository management rights")
				}
				resolved := call(t, delegate, http.MethodGet, "groups/"+group+"/repository", "", groupStatus)
				if strings.Contains(resolved, repoID) != (groupStatus == http.StatusOK) {
					t.Fatal("group resolution did not match repository read rights")
				}
				call(t, delegate, http.MethodGet, "repositories/"+foreignID+"/line-binding", "", http.StatusNotFound)
				call(t, delegate, http.MethodGet, "groups/"+foreignGroup+"/repository", "", http.StatusNotFound)
			})
		})
	}
	t.Run("unlink", func(t *testing.T) {
		unchanged(t, func() {
			change(t, owner, foreignID, foreignGroup, "unlink", unlink, http.StatusNotFound)
			change(t, delegate, repoID, group, "unlink", unlink, http.StatusNotFound)
			change(t, delegate, repoID, group, "link", link, http.StatusNotFound)
			isMember = false
			call(t, owner, http.MethodGet, "groups/"+group+"/repository", "", http.StatusNotFound)
			isMember = true
		})
		if _, err := repoRoot.Doc(repoID).Update(ctx, []firestore.Update{{Path: "status", Value: "INACTIVE"}}); err != nil {
			t.Fatal(err)
		}
		unchanged(t, func() {
			call(t, owner, http.MethodGet, "repositories/"+repoID+"/line-binding", "", http.StatusNotFound)
			call(t, owner, http.MethodGet, "groups/"+group+"/repository", "", http.StatusNotFound)
			change(t, owner, repoID, group, "unlink", unlink, http.StatusNotFound)
		})
		if _, err := repoRoot.Doc(repoID).Update(ctx, []firestore.Update{{Path: "status", Value: "ACTIVE"}}); err != nil {
			t.Fatal(err)
		}
		isMember = false
		change(t, owner, repoID, group, "unlink", unlink, http.StatusNoContent)
		unchanged(t, func() {
			change(t, owner, repoID, group, "unlink", unlink, http.StatusNoContent)
			body := call(t, owner, http.MethodGet, "repositories/"+repoID+"/line-binding", "", http.StatusOK)
			if strings.Contains(body, group) {
				t.Fatal("binding remains visible after unlink")
			}
		})
	})
}
