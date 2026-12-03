package entity

import (
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	"slices"
	"testing"
)

func TestCloseAndReopenExistingIssues(t *testing.T) {
	for _, state := range []string{"open"} {
		current := issue.Issue{Title: "Repair", CreatorID: "creator", Version: 4, State: state}
		update := issue.Update{Content: issue.Content{Title: current.Title}, ExpectedVersion: current.Version, State: "closed"}
		if _, err := ApplyAuthorizedUpdate(current, "viewer", update, false); !errors.Is(err, ErrForbidden) {
			t.Fatalf("viewer closing %s: %v", state, err)
		}
		closed, err := ApplyAuthorizedUpdate(current, "creator", update, false)
		if err != nil || closed.State != "closed" || closed.CloseReason != "completed" || closed.Version != 5 {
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
	input := issue.Update{Content: issue.Content{Title: "repair"}, ExpectedVersion: 1, State: "closed", AssigneeIDs: &[]string{assignee}, CloseReason: &reason}
	if _, err := ApplyAuthorizedUpdate(current, assignee, input, false); err != ErrForbidden {
		t.Fatalf("assignment without management: %v", err)
	}
	closed, err := ApplyAuthorizedUpdate(current, "manager", input, true)
	if err != nil || !slices.Equal(closed.AssigneeIDs, []string{assignee}) || closed.CloseReason != reason || closed.CreatorID != "author" {
		t.Fatalf("closed: %+v %v", closed, err)
	}
	input = issue.Update{Content: issue.Content{Title: "repair"}, ExpectedVersion: 2, State: "open"}
	if _, err := ApplyAuthorizedUpdate(closed, assignee, input, false); err != ErrForbidden {
		t.Fatalf("assignee reopened: %v", err)
	}
	reopened, err := ApplyAuthorizedUpdate(closed, "author", input, false)
	if err != nil || reopened.CloseReason != "" || !slices.Equal(reopened.AssigneeIDs, []string{assignee}) || reopened.Version != 3 {
		t.Fatalf("reopened: %+v %v", reopened, err)
	}
}

func TestAssigneeSetNormalizationAndConcurrency(t *testing.T) {
	a, b := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	current := issue.Issue{CreatorID: a, Title: "original", State: "open", Version: 7, AssigneeIDs: []string{b}}
	requested := []string{b, a}
	input := issue.Update{Content: issue.Content{Title: "original"}, State: "open", ExpectedVersion: 7, AssigneeIDs: &requested}
	updated, err := ApplyAuthorizedUpdate(current, a, input, true)
	if err != nil || !slices.Equal(updated.AssigneeIDs, []string{a, b}) || updated.Version != 8 || requested[0] != b {
		t.Fatalf("replacement: %+v %v", updated, err)
	}
	if _, err = ApplyAuthorizedUpdate(updated, a, input, true); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale replacement: %v", err)
	}
	input.ExpectedVersion = 8
	if _, err = ApplyAuthorizedUpdate(updated, a, input, false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("explicit no-op without triage: %v", err)
	}
	for _, invalid := range [][]string{{a, a}, {""}, make([]string, 11)} {
		input.AssigneeIDs = &invalid
		if _, err = ApplyAuthorizedUpdate(updated, a, input, true); !errors.Is(err, ErrInput) {
			t.Fatalf("invalid replacement %+v: %v", invalid, err)
		}
	}
	input.AssigneeIDs = &[]string{}
	cleared, err := ApplyAuthorizedUpdate(updated, a, input, true)
	if err != nil || cleared.AssigneeIDs == nil || len(cleared.AssigneeIDs) != 0 || cleared.Version != 9 {
		t.Fatalf("clear: %+v %v", cleared, err)
	}
}
