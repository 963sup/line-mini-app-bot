package entity

import (
	labeldomain "github.com/963sup/line-mini-app-bot/internal/business/label/domain"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	issuepolicy "github.com/963sup/line-mini-app-bot/internal/business/issue/domain/policy"
)

var (
	ErrInput            = errors.New("invalid issue input")
	ErrNotFound         = errors.New("issue not found")
	ErrForbidden        = errors.New("issue operation is forbidden")
	ErrConflict         = errors.New("issue version conflict")
	ErrCreationConflict = errors.New("issue creation key conflict")
)

type Issue struct {
	AssigneeID, CloseReason, MilestoneID            string
	ID, RepositoryID, Title, Body, State, CreatorID string
	Number, Version                                 int64
	CreatedAt, UpdatedAt                            time.Time
	LabelIDs                                        []string
}

func (v Issue) CanEdit(actor string) bool { return actor != "" && actor == v.CreatorID }

type (
	Content struct{ Title, Body string }
	Update  struct {
		Content
		State                   string
		ExpectedVersion         int64
		LabelIDs                *[]string
		MilestoneID             *string
		AssigneeID, CloseReason *string
	}
)

func Normalize(c Content) (Content, error) {
	c.Title, c.Body = strings.TrimSpace(c.Title), strings.TrimSpace(c.Body)
	if !utf8.ValidString(c.Title) || !utf8.ValidString(c.Body) || c.Title == "" || utf8.RuneCountInString(c.Title) > 120 || utf8.RuneCountInString(c.Body) > 8000 {
		return Content{}, ErrInput
	}
	return c, nil
}

// RequiresTriage identifies protected fields against the transaction's current issue.
func (input Update) RequiresTriage(current Issue, actor string) bool {
	return input.AssigneeID != nil && *input.AssigneeID != current.AssigneeID ||
		input.LabelIDs != nil || input.MilestoneID != nil ||
		!current.CanEdit(actor) && (input.State != current.State || input.CloseReason != nil)
}

func ApplyAuthorizedUpdate(current Issue, actor string, input Update, triageAuthorized bool) (Issue, error) {
	if !triageAuthorized && input.RequiresTriage(current, actor) {
		return Issue{}, ErrForbidden
	}
	author := current.CanEdit(actor)
	assignment := current.AssigneeID
	if input.AssigneeID != nil {
		assignment = *input.AssigneeID
		if assignment != "" && !repositoryentity.ValidTypedOwner(repositoryentity.OwnerUser, assignment) {
			return Issue{}, ErrInput
		}
	}
	lifecycle := current.State != input.State || input.CloseReason != nil
	if actor == "" || (!author && (input.Title != current.Title || input.Body != current.Body || (!lifecycle && input.AssigneeID == nil && input.LabelIDs == nil && input.MilestoneID == nil))) {
		return Issue{}, ErrForbidden
	}
	content, err := Normalize(input.Content)
	if err != nil || !issuepolicy.ValidState(input.State) || input.ExpectedVersion < 1 {
		return Issue{}, ErrInput
	}
	if current.Version != input.ExpectedVersion {
		return Issue{}, ErrConflict
	}
	allowed := issuepolicy.CanTransition(current.State, input.State)
	if !allowed {
		return Issue{}, ErrInput
	}
	ids := current.LabelIDs
	if input.LabelIDs != nil {
		ids, err = labeldomain.NormalizeIDs(*input.LabelIDs)
		if err != nil {
			return Issue{}, ErrInput
		}
	}
	milestoneID := current.MilestoneID
	if input.MilestoneID != nil {
		milestoneID = *input.MilestoneID
		if milestoneID != "" && !repositoryentity.ValidID(milestoneID) {
			return Issue{}, ErrInput
		}
	}
	reason := current.CloseReason
	if input.State != "completed" {
		if input.CloseReason != nil {
			return Issue{}, ErrInput
		}
		reason = ""
	} else if input.CloseReason != nil {
		reason = *input.CloseReason
		if reason != "completed" && reason != "not_planned" {
			return Issue{}, ErrInput
		}
	}
	if assignment == current.AssigneeID && reason == current.CloseReason && milestoneID == current.MilestoneID && current.Title == content.Title && current.Body == content.Body && current.State == input.State && slices.Equal(current.LabelIDs, ids) {
		return current, nil
	}
	if current.Version >= repositoryentity.MaxResourceNumber {
		return Issue{}, ErrConflict
	}
	current.Title, current.Body, current.State = content.Title, content.Body, input.State
	current.AssigneeID, current.CloseReason = assignment, reason
	current.MilestoneID = milestoneID
	current.LabelIDs = append([]string{}, ids...)
	current.Version++
	return current, nil
}
