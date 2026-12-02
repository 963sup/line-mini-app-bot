package entity

import (
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	"testing"
)

func TestCloseAndReopenExistingIssues(t *testing.T) {
	for _, state := range []string{"open", "in_progress"} {
		current := issue.Issue{Title: "Repair", CreatorID: "creator", Version: 4, State: state}
		update := issue.Update{Content: issue.Content{Title: current.Title}, ExpectedVersion: current.Version, State: "completed"}
		if _, err := ApplyAuthorizedUpdate(current, "viewer", update, false); !errors.Is(err, ErrForbidden) {
			t.Fatalf("viewer closing %s: %v", state, err)
		}
		closed, err := ApplyAuthorizedUpdate(current, "creator", update, false)
		if err != nil || closed.State != "completed" || closed.Version != 5 {
			t.Fatalf("closing %s: %+v %v", state, closed, err)
		}
		update.State, update.ExpectedVersion = "open", closed.Version
		reopened, err := ApplyAuthorizedUpdate(closed, "creator", update, false)
		if err != nil || reopened.State != "open" || reopened.Version != 6 {
			t.Fatalf("reopening: %+v %v", reopened, err)
		}
	}
}

func TestManagedIssueLifecycle(t *testing.T) {
	current := issue.Issue{CreatorID: "author", Title: "repair", State: "open", Version: 1}
	assignee, reason := "af248b23-935a-4f4b-8f43-c07ccf5fcd76", "not_planned"
	input := issue.Update{Content: issue.Content{Title: "repair"}, ExpectedVersion: 1, State: "completed", AssigneeID: &assignee, CloseReason: &reason}
	if _, err := ApplyAuthorizedUpdate(current, assignee, input, false); err != ErrForbidden {
		t.Fatalf("assignment without management: %v", err)
	}
	closed, err := ApplyAuthorizedUpdate(current, "manager", input, true)
	if err != nil || closed.AssigneeID != assignee || closed.CloseReason != reason || closed.CreatorID != "author" {
		t.Fatalf("closed: %+v %v", closed, err)
	}
	input = issue.Update{Content: issue.Content{Title: "repair"}, ExpectedVersion: 2, State: "open"}
	if _, err := ApplyAuthorizedUpdate(closed, assignee, input, false); err != ErrForbidden {
		t.Fatalf("assignee reopened: %v", err)
	}
	reopened, err := ApplyAuthorizedUpdate(closed, "author", input, false)
	if err != nil || reopened.CloseReason != "" || reopened.AssigneeID != assignee || reopened.Version != 3 {
		t.Fatalf("reopened: %+v %v", reopened, err)
	}
}
