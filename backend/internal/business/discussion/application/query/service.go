package query

import (
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	"context"
	"strings"
	"unicode/utf8"

	discussiondto "github.com/963sup/line-mini-app-bot/internal/business/discussion/application/dto"
	discussionport "github.com/963sup/line-mini-app-bot/internal/business/discussion/application/port"
	discussionentity "github.com/963sup/line-mini-app-bot/internal/business/discussion/domain/entity"
)

type Service struct{ discussionport.Access }

func (s *Service) List(ctx context.Context, actor, repositoryID string, f discussiondto.Filter) (discussiondto.Page, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussiondto.Page{}, err
	}
	f.Query = strings.TrimSpace(f.Query)
	if len(f.Cursor) > 1024 || !utf8.ValidString(f.Query) || utf8.RuneCountInString(f.Query) > 120 {
		return discussiondto.Page{}, discussionentity.ErrInput
	}
	return s.Store.List(ctx, r, actor, f)
}

func (s *Service) Get(ctx context.Context, actor, repositoryID, id string) (discussionentity.Discussion, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussionentity.Discussion{}, err
	}
	if !repositoryentity.ValidID(id) {
		return discussionentity.Discussion{}, discussionentity.ErrNotFound
	}
	return s.Store.Get(ctx, r, actor, id)
}

func (s *Service) ListComments(ctx context.Context, actor, repositoryID, id, cursor string) (discussiondto.CommentPage, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussiondto.CommentPage{}, err
	}
	if !repositoryentity.ValidID(id) {
		return discussiondto.CommentPage{}, discussionentity.ErrNotFound
	}
	if len(cursor) > 1024 {
		return discussiondto.CommentPage{}, discussionentity.ErrInput
	}
	return s.Store.ListComments(ctx, r, actor, id, cursor)
}
