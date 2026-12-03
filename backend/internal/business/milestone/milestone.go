// Package milestone defines the values handled by milestone commands and queries.
package milestone

import (
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"time"
)

var ErrNotFound = errors.New("milestones not found")

type Milestone struct {
	Author                                   *identity.Attribution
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
