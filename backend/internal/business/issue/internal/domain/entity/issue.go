package entity

import (
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/number"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	"github.com/963sup/line-mini-app-bot/internal/business/label"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

import (
	"slices"
	"strings"
	"unicode/utf8"

	issuepolicy "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/domain/policy"
)

var (
	ErrInput            = issue.ErrInput
	ErrNotFound         = issue.ErrNotFound
	ErrForbidden        = issue.ErrForbidden
	ErrConflict         = issue.ErrConflict
	ErrCreationConflict = issue.ErrCreationConflict
)

func Normalize(c issue.Content) (issue.Content, error) {
	c.Title, c.Body = strings.TrimSpace(c.Title), strings.TrimSpace(c.Body)
	if !utf8.ValidString(c.Title) || !utf8.ValidString(c.Body) || c.Title == "" || utf8.RuneCountInString(c.Title) > 120 || utf8.RuneCountInString(c.Body) > 8000 {
		return issue.Content{}, ErrInput
	}
	return c, nil
}

// RequiresTriage identifies protected fields against the transaction's current issue.
func RequiresTriage(input issue.Update, current issue.Issue, actor string) bool {
	return input.AssigneeIDs != nil ||
		input.LabelIDs != nil || input.MilestoneID != nil ||
		!current.CanEdit(actor) && (input.State != current.State || input.CloseReason != nil)
}

func ApplyAuthorizedUpdate(current issue.Issue, actor string, input issue.Update, triageAuthorized bool) (issue.Issue, error) {
	if !triageAuthorized && RequiresTriage(input, current, actor) {
		return issue.Issue{}, ErrForbidden
	}
	author := current.CanEdit(actor)
	assignment := current.AssigneeIDs
	if input.AssigneeIDs != nil {
		var err error
		assignment, err = NormalizeAssignees(*input.AssigneeIDs)
		if err != nil {
			return issue.Issue{}, err
		}
	}
	lifecycle := current.State != input.State || input.CloseReason != nil
	if actor == "" || (!author && (input.Title != current.Title || input.Body != current.Body || (!lifecycle && input.AssigneeIDs == nil && input.LabelIDs == nil && input.MilestoneID == nil))) {
		return issue.Issue{}, ErrForbidden
	}
	content, err := Normalize(input.Content)
	if err != nil || !issuepolicy.ValidState(input.State) || input.ExpectedVersion < 1 {
		return issue.Issue{}, ErrInput
	}
	if current.Version != input.ExpectedVersion {
		return issue.Issue{}, ErrConflict
	}
	if !issuepolicy.ValidState(current.State) {
		return issue.Issue{}, ErrInput
	}
	ids := current.LabelIDs
	if input.LabelIDs != nil {
		ids, err = label.NormalizeIDs(*input.LabelIDs)
		if err != nil {
			return issue.Issue{}, ErrInput
		}
	}
	milestoneID := current.MilestoneID
	if input.MilestoneID != nil {
		milestoneID = *input.MilestoneID
		if milestoneID != "" && !repository.ValidResourceID(milestoneID) {
			return issue.Issue{}, ErrInput
		}
	}
	reason := current.CloseReason
	if input.State != "closed" {
		if input.CloseReason != nil {
			return issue.Issue{}, ErrInput
		}
		reason = ""
	} else if input.CloseReason != nil {
		reason = *input.CloseReason
		if reason != "completed" && reason != "not_planned" {
			return issue.Issue{}, ErrInput
		}
	} else if reason == "" {
		reason = "completed"
	}
	if slices.Equal(assignment, current.AssigneeIDs) && reason == current.CloseReason && milestoneID == current.MilestoneID && current.Title == content.Title && current.Body == content.Body && current.State == input.State && slices.Equal(current.LabelIDs, ids) {
		return current, nil
	}
	if current.Version >= number.MaxSafeInteger {
		return issue.Issue{}, ErrConflict
	}
	current.Title, current.Body, current.State = content.Title, content.Body, input.State
	current.AssigneeIDs, current.CloseReason = assignment, reason
	current.MilestoneID = milestoneID
	current.LabelIDs = append([]string{}, ids...)
	current.Version++
	return current, nil
}

// NormalizeAssignees validates the complete replacement and returns stable user ID order.
func NormalizeAssignees(ids []string) ([]string, error) {
	if len(ids) > 10 {
		return nil, ErrInput
	}
	sorted := append([]string{}, ids...)
	slices.Sort(sorted)
	for i, id := range sorted {
		if !identity.ValidUserID(id) || i > 0 && sorted[i-1] == id {
			return nil, ErrInput
		}
	}
	return sorted, nil
}
