// Package discussion defines the business data and operations for discussions.
package discussion

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"time"
)

var (
	ErrInput            = errors.New("invalid discussion input")
	ErrNotFound         = errors.New("discussion or comment not found")
	ErrForbidden        = errors.New("only the author may edit")
	ErrConflict         = errors.New("discussion version conflict")
	ErrCreationConflict = errors.New("creation key conflict")
)

type Discussion struct {
	AudienceOnly                            bool
	Author                                  *identity.Attribution
	ID, RepositoryID, Title, Body, AuthorID string
	Number, Version                         int64
	CreatedAt, UpdatedAt                    time.Time
	LabelIDs                                []string
}

func (v Discussion) CanEdit(actor string) bool { return actor != "" && actor == v.AuthorID }

type Comment struct {
	AudienceOnly                                   bool
	Author                                         *identity.Attribution
	ID, RepositoryID, DiscussionID, Body, AuthorID string
	Version                                        int64
	CreatedAt, UpdatedAt                           time.Time
}

func (v Comment) CanEdit(actor string) bool { return actor != "" && actor == v.AuthorID }

type (
	Content struct{ Title, Body string }
	Update  struct {
		Content
		ExpectedVersion int64
		LabelIDs        *[]string
	}
)

type (
	Page struct {
		Items      []Discussion
		NextCursor string
	}
	CommentPage struct {
		Items      []Comment
		NextCursor string
	}
	Filter struct{ Cursor, Query string }
)

// Operations is the actor-scoped command and query contract for discussions.
type Operations interface {
	Create(ctx context.Context, actorID, repositoryID, idempotencyKey string, content Content) (Discussion, error)
	Update(ctx context.Context, actor, repositoryID, id string, input Update) (Discussion, error)
	CreateComment(ctx context.Context, actor, repositoryID, id, key, body string) (Comment, error)
	UpdateComment(ctx context.Context, actor, repositoryID, id, commentID, body string, version int64) (Comment, error)
	List(ctx context.Context, actor, repositoryID string, f Filter) (Page, error)
	Get(ctx context.Context, actor, repositoryID, id string) (Discussion, error)
	ListComments(ctx context.Context, actor, repositoryID, id, cursor string) (CommentPage, error)
}
