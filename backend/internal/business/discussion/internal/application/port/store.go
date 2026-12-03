package port

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/discussion"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

import (
	"context"
	"errors"
)

var ErrUnavailable = errors.New("discussion storage unavailable")

type (
	Repositories interface {
		ContentScope(context.Context, string, string) (repository.ContentScope, error)
	}
	Store interface {
		List(context.Context, repository.ContentScope, string, discussion.Filter) (discussion.Page, error)
		Get(context.Context, repository.ContentScope, string, string) (discussion.Discussion, error)
		Create(context.Context, repository.ContentScope, string, string, discussion.Content) (discussion.Discussion, error)
		RunUpdate(ctx context.Context, scope repository.ContentScope, actor, id string, update func(UpdateWork) (discussion.Discussion, error)) (discussion.Discussion, error)
		ListComments(context.Context, repository.ContentScope, string, string, string) (discussion.CommentPage, error)
		CreateComment(context.Context, repository.ContentScope, string, string, string, string) (discussion.Comment, error)
		UpdateComment(context.Context, repository.ContentScope, string, string, string, string, int64) (discussion.Comment, error)
	}
)

type Access struct {
	Repositories Repositories
	Store        Store
}

func (s *Access) Scope(ctx context.Context, actor, repositoryID string) (repository.ContentScope, error) {
	if s == nil || s.Store == nil || s.Repositories == nil {
		return repository.ContentScope{}, ErrUnavailable
	}
	r, err := s.Repositories.ContentScope(ctx, actor, repositoryID)
	if errors.Is(err, repository.ErrNotFound) {
		return repository.ContentScope{}, discussion.ErrNotFound
	}
	return r, err
}

type UpdateWork interface {
	CheckPermission(actor string, permission auth.RepositoryPermission) error
	Current() (discussion.Discussion, error)
	ValidateLabels([]string) error
	Save(actor string, previous, updated discussion.Discussion) error
}
