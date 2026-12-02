package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/963sup/line-mini-app-bot/internal/business/milestone"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

var ErrInput = errors.New("invalid milestones input")

var ErrNotFound = milestone.ErrNotFound

var ErrConflict = errors.New("version conflict")

var ErrCreationConflict = errors.New("creation key conflict")

var ErrUnavailable = errors.New("milestones unavailable")

func Normalize(c milestone.Content) (milestone.Content, error) {
	c.Title = strings.TrimSpace(c.Title)
	c.Body = strings.TrimSpace(c.Body)
	if !utf8.ValidString(c.Title) || !utf8.ValidString(c.Body) || c.Title == "" || utf8.RuneCountInString(c.Title) > 120 || utf8.RuneCountInString(c.Body) > 8000 {
		return milestone.Content{}, ErrInput
	}
	if c.DueDate != "" {
		if _, e := time.Parse("2006-01-02", c.DueDate); e != nil {
			return milestone.Content{}, ErrInput
		}
	}
	return c, nil
}

// SetIssueCounts derives progress from Issue's authoritative state counts.
func SetIssueCounts(v *milestone.Milestone, open, inProgress, completed int64) {
	v.IssueCount = open + inProgress + completed
	v.CompletedIssueCount = completed
}

func ValidState(state string) bool { return state == "open" || state == "completed" }

func CheckUpdate(current milestone.Milestone, version int64) error {

	if version < 1 {
		return ErrInput
	}
	if current.Version != version {
		return ErrConflict
	}
	return nil
}

func ApplyUpdate(current milestone.Milestone, input milestone.Update) (milestone.Milestone, error) {
	if e := CheckUpdate(current, input.ExpectedVersion); e != nil {
		return milestone.Milestone{}, e
	}
	c, e := Normalize(input.Content)
	if e != nil {
		return milestone.Milestone{}, e
	}
	if !ValidState(input.State) {
		return milestone.Milestone{}, ErrInput
	}
	if c.Title == current.Title && c.Body == current.Body && c.DueDate == current.DueDate && input.State == current.State {
		return current, nil
	}
	if current.Version >= repository.MaxResourceNumber {
		return milestone.Milestone{}, ErrConflict
	}
	current.Title = c.Title
	current.Body = c.Body
	current.DueDate = c.DueDate
	current.State = input.State
	current.Version++
	return current, nil
}
