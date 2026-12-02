// Package milestone defines the values handled by milestone commands and queries.
package milestone

import (
	"errors"
	"time"
)

var ErrNotFound = errors.New("milestones not found")

type Milestone struct {
	CanEdit                                  bool
	ID, RepositoryID, Title, Body, CreatorID string
	Version                                  int64
	CreatedAt, UpdatedAt                     time.Time
	IssueCount, CompletedIssueCount          int64
	State, DueDate                           string
}

type Content struct {
	Title, Body string
	DueDate     string
}

type Update struct {
	Content
	ExpectedVersion int64
	State           string
}

type Page struct {
	Items      []Milestone
	NextCursor string
}
