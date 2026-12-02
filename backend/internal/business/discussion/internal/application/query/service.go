package query

import (
	"github.com/963sup/line-mini-app-bot/internal/business/discussion"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

import (
	"context"
	"strings"
	"unicode/utf8"

	discussionport "github.com/963sup/line-mini-app-bot/internal/business/discussion/internal/application/port"
)

type Service struct{ discussionport.Access }

func (s *Service) List(ctx context.Context, actor, repositoryID string, f discussion.Filter) (discussion.Page, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussion.Page{}, err
	}
	f.Query = strings.TrimSpace(f.Query)
	if len(f.Cursor) > 1024 || !utf8.ValidString(f.Query) || utf8.RuneCountInString(f.Query) > 120 {
		return discussion.Page{}, discussion.ErrInput
	}
	return s.Store.List(ctx, r, actor, f)
}

func (s *Service) Get(ctx context.Context, actor, repositoryID, id string) (discussion.Discussion, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussion.Discussion{}, err
	}
	if !repository.ValidResourceID(id) {
		return discussion.Discussion{}, discussion.ErrNotFound
	}
	return s.Store.Get(ctx, r, actor, id)
}

func (s *Service) ListComments(ctx context.Context, actor, repositoryID, id, cursor string) (discussion.CommentPage, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussion.CommentPage{}, err
	}
	if !repository.ValidResourceID(id) {
		return discussion.CommentPage{}, discussion.ErrNotFound
	}
	if len(cursor) > 1024 {
		return discussion.CommentPage{}, discussion.ErrInput
	}
	return s.Store.ListComments(ctx, r, actor, id, cursor)
}
