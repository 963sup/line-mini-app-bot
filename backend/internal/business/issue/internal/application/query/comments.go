package query

import (
	"context"

	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

func (s *Operations) ListComments(ctx context.Context, actor, repositoryID, id, cursor string) (issue.CommentPage, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return issue.CommentPage{}, err
	}
	if !repository.ValidResourceID(id) {
		return issue.CommentPage{}, issue.ErrNotFound
	}
	if len(cursor) > 1024 {
		return issue.CommentPage{}, issue.ErrInput
	}
	return s.Store.ListComments(ctx, r, actor, id, cursor)
}
