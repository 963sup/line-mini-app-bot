// Package issue defines the business data and operations for issues.
package issue

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"time"
)

var (
	ErrInput            = errors.New("invalid issue input")
	ErrNotFound         = errors.New("issue not found")
	ErrForbidden        = errors.New("issue operation is forbidden")
	ErrConflict         = errors.New("issue version conflict")
	ErrCreationConflict = errors.New("issue creation key conflict")
)

type Issue struct {
	AudienceOnly                                    bool
	CanViewAssignee                                 bool
	Author                                          *identity.Attribution
	AssigneeIDs                                     []string
	CloseReason, MilestoneID                        string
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
		State           string
		ExpectedVersion int64
		LabelIDs        *[]string
		MilestoneID     *string
		AssigneeIDs     *[]string
		CloseReason     *string
	}
)

type Page struct {
	Items      []Issue
	NextCursor string
}
type Filter struct{ Cursor, State, Query string }

// Operations is the actor-scoped command and query contract for issues.
type Operations interface {
	CommentOperations
	Create(ctx context.Context, actorID, repositoryID, idempotencyKey string, content Content) (Issue, error)
	Update(ctx context.Context, actor, repositoryID, id string, input Update) (Issue, error)
	List(ctx context.Context, actor, repositoryID string, filter Filter) (Page, error)
	Get(ctx context.Context, actor, repositoryID, id string) (Issue, error)
}
