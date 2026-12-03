package issue

import (
	"context"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/business/identity"
)

type Comment struct {
	Author                                    *identity.Attribution
	ID, RepositoryID, IssueID, Body, AuthorID string
	Version                                   int64
	CreatedAt, UpdatedAt                      time.Time
}
type CommentPage struct {
	Items      []Comment
	NextCursor string
}
type CommentOperations interface {
	CreateComment(ctx context.Context, actor, repositoryID, id, key, body string) (Comment, error)
	ListComments(ctx context.Context, actor, repositoryID, id, cursor string) (CommentPage, error)
}
