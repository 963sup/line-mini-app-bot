package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	objecthttp "github.com/963sup/line-mini-app-bot/internal/business/object/adapter/http"
	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	objecttemplate "github.com/963sup/line-mini-app-bot/internal/business/object/domain/template"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/firestore"
	spacehttp "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/http/space"
	statisticshttp "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/http/statistics"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	discussionhttp "github.com/963sup/line-mini-app-bot/internal/business/discussion/adapter/http"
	discussiondto "github.com/963sup/line-mini-app-bot/internal/business/discussion/application/dto"
	discussionentity "github.com/963sup/line-mini-app-bot/internal/business/discussion/domain/entity"
	explorehttp "github.com/963sup/line-mini-app-bot/internal/business/explore/adapter/http"
	issuehttp "github.com/963sup/line-mini-app-bot/internal/business/issue/adapter/http"
	issuedto "github.com/963sup/line-mini-app-bot/internal/business/issue/application/dto"
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/domain/entity"
	labelhttp "github.com/963sup/line-mini-app-bot/internal/business/label/adapter/http"
	milestonehttp "github.com/963sup/line-mini-app-bot/internal/business/milestone/adapter/http"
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

	t.Run("assignment and close reason survive reload and reopen", func(t *testing.T) {
		reason := "not_planned"
		update := issueentity.Update{Content: content, State: "completed", ExpectedVersion: classifiedIssue.Version, CloseReason: &reason, AssigneeID: &actor}
		outsider := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		update.AssigneeID = &outsider
		if _, err := issues.Update(ctx, actor, local, work.ID, update); !errors.Is(err, issueentity.ErrNotFound) {
			t.Fatalf("ineligible assignment: %v", err)
		}
		update.AssigneeID = &actor
		closed, err := issues.Update(ctx, actor, local, work.ID, update)
		if err != nil {
			t.Fatal(err)
		}
		stored, err := issues.Get(ctx, actor, local, work.ID)
		if err != nil || stored.CloseReason != reason || stored.AssigneeID != actor {
			t.Fatalf("persisted closure: %+v %v", stored, err)
		}
		update.State, update.CloseReason, update.AssigneeID, update.ExpectedVersion = "open", nil, nil, closed.Version
		reopened, err := issues.Update(ctx, actor, local, work.ID, update)
		if err != nil || reopened.CloseReason != "" || reopened.AssigneeID != actor {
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
	if _, err := repositories.Doc(visible).Update(ctx, []firestore.Update{{Path: "discoverable", Value: false}}); err != nil {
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
	store := &repodb.Store{Client: client, ChannelID: client.Collection("channels").NewDoc().ID, FormalOwner: func(_ *firestore.Transaction, _ *firestore.DocumentRef, id string) (string, error) {
		if id == org {
			return owner, nil
		}
		return "", nil
	}}
	if err := store.CreateRepository(ctx, owner, rid, "roles", "ORGANIZATION", org); err != nil {
		t.Fatal(err)
	}
	catalog := &repoapp.Service{Store: store}
	labels, goals, _ := newRepositoryContentStores(store)
	issues := newIssues(labels, goals, catalog, store)
	milestones := newMilestones(catalog, goals)
	content := issueentity.Content{Title: "Inspect"}
	item, err := issues.Create(ctx, owner, rid, "create-issue-role", content)
	if err != nil {
		t.Fatal(err)
	}
	goalContent := milestonedomain.Content{Title: "Release"}
	goal, err := milestones.Create(ctx, owner, rid, "create-goal-role", goalContent)
	if err != nil {
		t.Fatal(err)
	}
	setRole := func(role authorizationdomain.RepositoryRole) {
		t.Helper()
		if err := store.SetCollaboration(ctx, rid, owner, actor, role); err != nil {
			t.Fatal(err)
		}
	}
	setRole("read")
	authored, err := issues.Create(ctx, actor, rid, "create-author-lifecycle", content)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	issuehttp.Register(mux, issues, repositoryTestActor(actor))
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
	otherRepository := strings.Repeat("2", 32)
	if err := store.CreateRepository(ctx, actor, otherRepository, "other", "USER", actor); err != nil {
		t.Fatal(err)
	}
	editBody(otherRepository, authored.ID, authored.Version, 404)
	setRole("")
	editBody(rid, authored.ID, authored.Version, 404)
	preserved, err = issues.Get(ctx, owner, rid, authored.ID)
	if err != nil || !reflect.DeepEqual(preserved, authored) {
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
		{"completed", "completed"}, {"completed", "not_planned"}, {"open", ""},
	} {
		change := issueentity.Update{Content: content, ExpectedVersion: authored.Version, State: transition.state}
		if transition.reason != "" {
			change.CloseReason = &transition.reason
		}
		setRole("")
		if _, err := issues.Update(ctx, actor, rid, authored.ID, change); !errors.Is(err, issueentity.ErrNotFound) {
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
	update := issueentity.Update{Content: content, ExpectedVersion: item.Version, State: item.State, AssigneeID: &actor}
	if _, err := issues.Update(ctx, actor, rid, item.ID, update); !errors.Is(err, issueentity.ErrNotFound) {
		t.Fatalf("reader assigned issue: %v", err)
	}
	setRole("triage")
	assigned, err := issues.Update(ctx, actor, rid, item.ID, update)
	if err != nil || assigned.AssigneeID != actor || assigned.Version != item.Version+1 {
		t.Fatalf("triage assignment: %+v %v", assigned, err)
	}
	change := milestonedomain.Update{Content: goalContent, State: "completed", ExpectedVersion: goal.Version}
	if _, err := milestones.Update(ctx, actor, rid, goal.ID, change); !errors.Is(err, milestonedomain.ErrNotFound) {
		t.Fatalf("triage edited milestone: %v", err)
	}
	if _, err := milestones.Create(ctx, actor, rid, "denied-create-goal", goalContent); !errors.Is(err, milestonedomain.ErrNotFound) {
		t.Fatalf("triage created milestone: %v", err)
	}
	setRole("moderate")
	updated, err := milestones.Update(ctx, actor, rid, goal.ID, change)
	if err != nil || updated.Version != goal.Version+1 || !updated.CanEdit {
		t.Fatalf("non-author edit: %+v %v", updated, err)
	}
	stale, err := catalog.ContentScope(ctx, actor, rid)
	if err != nil {
		t.Fatal(err)
	}
	setRole("read")
	downgraded, err := goals.GetMilestone(ctx, stale, actor, goal.ID)
	if err != nil || downgraded.CanEdit {
		t.Fatalf("downgraded role: %+v %v", downgraded, err)
	}
	page, err := goals.ListMilestones(ctx, stale, actor, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].CanEdit {
		t.Fatalf("downgraded listing: %+v %v", page, err)
	}
	setRole("")
	if _, err := goals.GetMilestone(ctx, stale, actor, goal.ID); !errors.Is(err, milestonedomain.ErrNotFound) {
		t.Fatalf("stale detail: %v", err)
	}
	if page, err := goals.ListMilestones(ctx, stale, actor, ""); !errors.Is(err, milestonedomain.ErrNotFound) || len(page.Items) != 0 {
		t.Fatalf("stale list: %+v %v", page, err)
	}
	if _, err := issues.Get(ctx, actor, rid, item.ID); !errors.Is(err, issueentity.ErrNotFound) {
		t.Fatalf("revoked read: %v", err)
	}
	change.State = "open"
	change.ExpectedVersion = updated.Version
	if _, err := milestones.Update(ctx, actor, rid, goal.ID, change); !errors.Is(err, milestonedomain.ErrNotFound) {
		t.Fatalf("revoked update: %v", err)
	}
	current, err := milestones.Get(ctx, owner, rid, goal.ID)
	if err != nil || current.Version != updated.Version || current.State != updated.State {
		t.Fatalf("denial changed milestone: %+v %v", current, err)
	}
	if foreign, err := milestones.List(ctx, actor, otherRepository, ""); err != nil || len(foreign.Items) != 0 {
		t.Fatalf("foreign milestone list: %+v %v", foreign, err)
	}
	if _, err := milestones.Get(ctx, actor, otherRepository, goal.ID); !errors.Is(err, milestonedomain.ErrNotFound) {
		t.Fatalf("foreign milestone detail: %v", err)
	}
	if _, err := milestones.Update(ctx, actor, otherRepository, goal.ID, change); !errors.Is(err, milestonedomain.ErrNotFound) {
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
	if _, err := goals.CreateMilestone(ctx, stale, actor, createKey, goalContent); !errors.Is(err, milestonedomain.ErrNotFound) {
		t.Fatalf("revoked replay: %v", err)
	}
	parent := client.Collection("channels").Doc(store.ChannelID).Collection("repositories").Doc(rid)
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
		if _, err := goals.UpdateMilestone(ctx, stale, actor, goal.ID, change); !errors.Is(err, milestonedomain.ErrNotFound) {
			t.Fatalf("stale milestone update: %v", err)
		}
		if _, err := goals.CreateMilestone(ctx, stale, actor, "new-denied-create", goalContent); !errors.Is(err, milestonedomain.ErrNotFound) {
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
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-role-matrix")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const actor = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const org = "11111111-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	channel := client.Collection("channels").NewDoc().ID
	catalog, store, err := newRepositories(true, func() (*firestore.Client, error) { return client, nil }, channel, &orgdb.Store{DB: client, Channel: channel, ParentIDs: membershipdb.ParentIDs})
	if err != nil {
		t.Fatal(err)
	}
	store.FormalOwner = func(_ *firestore.Transaction, _ *firestore.DocumentRef, id string) (string, error) {
		if id == org {
			return owner, nil
		}
		return "", nil
	}
	labels, goals, _ := newRepositoryContentStores(store)
	issues := newIssues(labels, goals, catalog, store)
	miles := newMilestones(catalog, goals)
	labelService := newLabels(catalog, labels)
	mux := http.NewServeMux()
	auth := repositoryTestActor(actor)
	repohttp.Register(mux, catalog, auth)
	issuehttp.Register(mux, issues, auth)
	labelhttp.Register(mux, labelService, auth)
	milestonehttp.Register(mux, miles, auth)
	topics := newDiscussions(labels, catalog, store)
	objects := newObjects(catalog, store)
	spaces := newRepositorySpaces(catalog, store)
	discussionhttp.Register(mux, topics, auth)
	objecthttp.Register(mux, objects, auth)
	spacehttp.Register(mux, spaces, auth)
	statisticshttp.Register(mux, newStatistics(store), auth)
	const otherRepo = "ffffffffffffffffffffffffffffffff"
	if err := store.CreateRepository(ctx, owner, otherRepo, "private", "USER", owner); err != nil {
		t.Fatal(err)
	}
	foreignObject, err := objects.Create(ctx, owner, otherRepo, "foreign-object-key", objectentity.Content{Name: "private object", Type: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	foreignTemplate, err := objects.CreateTemplate(ctx, owner, otherRepo, "foreign-template-key", objectdto.TemplateCreation{Name: "private kit", Nodes: []objecttemplate.Node{{ID: "root", Name: "private root"}}})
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
			if err := store.CreateRepository(ctx, owner, rid, "roles", "ORGANIZATION", org); err != nil {
				t.Fatal(err)
			}
			if tc.role != "" {
				if err := store.SetCollaboration(ctx, rid, owner, actor, tc.role); err != nil {
					t.Fatal(err)
				}
			}
			issue, err := issues.Create(ctx, owner, rid, "create-issue-seed", issueentity.Content{Title: "original"})
			if err != nil {
				t.Fatal(err)
			}
			mile, err := miles.Create(ctx, owner, rid, "create-milestone-seed", milestonedomain.Content{Title: "original"})
			if err != nil {
				t.Fatal(err)
			}
			label, err := labelService.Create(ctx, owner, rid, "create-label-seed", "original")
			if err != nil {
				t.Fatal(err)
			}
			topic, err := topics.Create(ctx, owner, rid, "create-topic-seed", discussionentity.Content{Title: "original"})
			if err != nil {
				t.Fatal(err)
			}
			object, err := objects.Create(ctx, owner, rid, "create-object-seed", objectentity.Content{Name: "Pump", Type: "Work", Quantity: "1", Unit: "SET"})
			if err != nil {
				t.Fatal(err)
			}
			tmpl, err := objects.CreateTemplate(ctx, owner, rid, "matrix-template-create", objectdto.TemplateCreation{Name: "kit", Nodes: []objecttemplate.Node{{ID: "root", Name: "Main"}}})
			if err != nil {
				t.Fatal(err)
			}
			space, err := spaces.Create(ctx, owner, rid, "create-space-seed", "Main")
			if err != nil {
				t.Fatal(err)
			}
			call := func(method, path, body string, allowed bool) string {
				t.Helper()
				req := httptest.NewRequest(method, strings.TrimSuffix("/api/v1/repositories/"+rid+"/"+path, "/"), strings.NewReader(body))
				if body != "" {
					req.Header.Set("Content-Type", "application/json")
				}
				if method == "POST" {
					req.Header.Set("Idempotency-Key", "role-matrix-create-"+firestorekey.Digest([]byte(path))[:16])
				}
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, req)
				want := http.StatusNotFound
				if allowed {
					want = http.StatusOK
				}
				if w.Code != want {
					t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
				}
				return w.Body.String()
			}
			for _, path := range []string{"", "objects", "objects?parentId=" + object.ID, "object-templates", "object-templates/" + tmpl.ID, "statistics", "discussions", "discussions/" + topic.ID, "discussions/" + topic.ID + "/comments", "objects/" + object.ID, "object-quantity-changes", "spaces/" + space.ID, "issues", "issues/" + issue.ID, "milestones", "milestones/" + mile.ID, "labels"} {
				call("GET", path, "", tc.read)
			}
			call("GET", "objects/"+foreignObject.ID, "", false)
			call("GET", "object-templates/"+foreignTemplate.ID, "", false)
			if tc.read {
				child, err := objects.Create(ctx, owner, rid, "child-object-key", objectentity.Content{Name: "child", ParentID: object.ID, Type: "Work"})
				if err != nil {
					t.Fatal(err)
				}
				update := objectentity.Update{Content: object.Content, ExpectedVersion: object.Version}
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
			repositoryRef := client.Collection("channels").Doc(store.ChannelID).Collection("repositories").Doc(rid)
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
			call("PATCH", "", `{"address":{"countryCode":"TW","postalCode":"100","addressLine":"Test"},"expectedVersion":1}`, tc.role == "maintain" || tc.role == "admin")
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
					_, err = miles.Update(ctx, owner, rid, mile.ID, milestonedomain.Update{Content: milestonedomain.Content{Title: before.Title}, State: state, ExpectedVersion: before.Version})
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			const colleague = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
			if err := store.SetCollaboration(ctx, rid, owner, colleague, authorizationdomain.RoleRead); err != nil {
				t.Fatal(err)
			}
			assignmentBody := func(target string, version int64) string {
				return fmt.Sprintf(`{"title":"original","body":"","state":"open","expectedVersion":%d,"assigneeId":%q}`, version, target)
			}
			getIssue := func() issueentity.Issue {
				t.Helper()
				value, err := issues.Get(ctx, owner, rid, issue.ID)
				if err != nil {
					t.Fatal(err)
				}
				return value
			}
			assignPath := "issues/" + issue.ID
			for _, target := range []string{owner, colleague, ""} {
				before := getIssue()
				call("PATCH", assignPath, assignmentBody(target, before.Version), tc.triage)
				after := getIssue()
				if tc.triage {
					if after.AssigneeID != target || after.Version != before.Version+1 || after.CreatorID != owner {
						t.Fatalf("incorrect assignment: %+v", after)
					}
				} else {
					if !reflect.DeepEqual(before, after) {
						t.Fatal("denied assignment changed issue")
					}
					// Exercise the next transition from the same starting state for every role.
					_, err := issues.Update(ctx, owner, rid, issue.ID, issueentity.Update{Content: issueentity.Content{Title: "original"}, State: "open", ExpectedVersion: before.Version, AssigneeID: &target})
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			// Exercise independent classification and lifecycle transitions against the same actor.
			reasonDone, reasonDeclined, empty := "completed", "not_planned", ""
			labelsOn, labelsOff := []string{label.ID}, []string{}
			nextMilestone, err := miles.Create(ctx, owner, rid, "create-next-milestone", milestonedomain.Content{Title: "second"})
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
				{state: "completed", reason: &reasonDone}, {state: "completed", reason: &reasonDeclined}, {state: "open"},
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
					if err := store.SetCollaboration(ctx, rid, owner, actor, ""); err != nil {
						t.Fatal(err)
					}
					call("PATCH", assignPath, string(body), false)
					if !reflect.DeepEqual(before, getIssue()) {
						t.Fatal("revoked classification changed issue")
					}
					if err := store.SetCollaboration(ctx, rid, owner, actor, tc.role); err != nil {
						t.Fatal(err)
					}
				}
				call("PATCH", assignPath, string(body), tc.triage)
				after := getIssue()
				if !tc.triage {
					if !reflect.DeepEqual(before, after) {
						t.Fatal("denied classification or lifecycle change modified issue")
					}
					_, err := issues.Update(ctx, owner, rid, issue.ID, issueentity.Update{Content: issueentity.Content{Title: "original"}, State: change.state, CloseReason: change.reason, MilestoneID: change.milestone, LabelIDs: change.labels, ExpectedVersion: before.Version})
					if err != nil {
						t.Fatal(err)
					}
				} else if after.Version != before.Version+1 || after.State != change.state || change.reason != nil && after.CloseReason != *change.reason || change.milestone != nil && after.MilestoneID != *change.milestone || change.labels != nil && !slices.Equal(after.LabelIDs, *change.labels) {
					t.Fatalf("unexpected issue after %s: %+v", body, after)
				}
			}
			if err := store.SetCollaboration(ctx, rid, owner, colleague, ""); err != nil {
				t.Fatal(err)
			}
			before := getIssue()
			call("PATCH", assignPath, assignmentBody(colleague, before.Version), false)
			if err := store.SetCollaboration(ctx, rid, owner, actor, ""); err != nil {
				t.Fatal(err)
			}
			scope, err := catalog.ContentScope(ctx, owner, rid)
			if err != nil {
				t.Fatal(err)
			}
			issueStore, topicStore := issues.Queries.Store, topics.Queries.Store
			if page, err := objects.Templates.GetTemplate(ctx, scope, actor, tmpl.ID); !errors.Is(err, objectentity.ErrNotFound) || page.ID != "" {
				t.Fatal("revoked template detail", err)
			}
			for _, path := range []string{"", "statistics", "objects", "objects?parentId=" + object.ID, "objects/" + object.ID, "object-templates", "object-templates/" + tmpl.ID, "object-quantity-changes"} {
				call("GET", path, "", false)
			}
			beforeReplay := contentSnapshot()
			if row, err := issueStore.Get(ctx, scope, actor, issue.ID); !errors.Is(err, issueentity.ErrNotFound) || row.ID != "" {
				t.Fatal("revoked issue detail", err)
			}
			if page, err := issueStore.List(ctx, scope, actor, issuedto.Filter{}); !errors.Is(err, issueentity.ErrNotFound) || len(page.Items) != 0 {
				t.Fatal("revoked issue list", err)
			}
			if row, err := topicStore.Get(ctx, scope, actor, topic.ID); !errors.Is(err, discussionentity.ErrNotFound) || row.ID != "" {
				t.Fatal("revoked discussion detail", err)
			}
			if page, err := topicStore.List(ctx, scope, actor, discussiondto.Filter{}); !errors.Is(err, discussionentity.ErrNotFound) || len(page.Items) != 0 {
				t.Fatal("revoked discussion list", err)
			}
			if page, err := topicStore.ListComments(ctx, scope, actor, topic.ID, ""); !errors.Is(err, discussionentity.ErrNotFound) || len(page.Items) != 0 {
				t.Fatal("revoked comments list", err)
			}
			keyFor := func(path string) string { return "role-matrix-create-" + firestorekey.Digest([]byte(path))[:16] }
			if _, err := issueStore.Create(ctx, scope, actor, keyFor("issues"), issueentity.Content{Title: "actor issue"}); !errors.Is(err, issueentity.ErrNotFound) {
				t.Fatal("revoked issue creation", err)
			}
			if _, err := topicStore.Create(ctx, scope, actor, keyFor("discussions"), discussionentity.Content{Title: "actor discussion"}); !errors.Is(err, discussionentity.ErrNotFound) {
				t.Fatal("revoked discussion creation", err)
			}
			if _, err := topicStore.CreateComment(ctx, scope, actor, topic.ID, keyFor("discussions/"+topic.ID+"/comments"), "actor comment"); !errors.Is(err, discussionentity.ErrNotFound) {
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
			call("PATCH", assignPath, assignmentBody(owner, before.Version), false)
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
		return tx.Create(state, map[string]any{"ownerUserId": previous, "membershipOwnerVersion": 1})
	})
	if err != nil {
		t.Fatal(err)
	}
	members := newMembershipStore(client, root.ID)
	owners := &orgdb.Store{DB: client, Channel: root.ID, ParentIDs: membershipdb.ParentIDs, OrganizationMember: members.OrganizationMember}
	catalog, store, err := newRepositories(true, func() (*firestore.Client, error) { return client, nil }, root.ID, owners)
	if err != nil {
		t.Fatal(err)
	}
	var expected []string
	for i := 1; i <= 11; i++ {
		id := fmt.Sprintf("%032x", i)
		if err := store.CreateRepository(ctx, previous, id, "transfer", "ORGANIZATION", org); err != nil {
			t.Fatal(err)
		}
		expected = append(expected, id)
	}
	check := func(user, filter string, want []string) {
		t.Helper()
		var got []string
		cursor := ""
		for pages := 0; ; pages++ {
			if pages > 2 {
				t.Fatal("cursor did not advance")
			}
			page, err := catalog.List(ctx, user, cursor, filter)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range page.Items {
				got = append(got, r.ID)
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
	if _, err = state.Update(ctx, []firestore.Update{{Path: "ownerUserId", Value: successor}, {Path: "membershipOwnerVersion", Value: 2}}); err != nil {
		t.Fatal(err)
	}
	check(previous, "", nil)
	check(successor, "", expected)
	check(successor, org, expected)
	mux := http.NewServeMux()
	repohttp.Register(mux, catalog, repositoryTestActor(successor))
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
