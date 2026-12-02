package port

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	"context"
	"errors"

	discussiondto "github.com/963sup/line-mini-app-bot/internal/business/discussion/application/dto"
	discussionentity "github.com/963sup/line-mini-app-bot/internal/business/discussion/domain/entity"
)

var ErrUnavailable = errors.New("discussion storage unavailable")

type (
	Repositories interface {
		ContentScope(context.Context, string, string) (repositorydto.ContentScope, error)
	}
	Store interface {
		List(context.Context, repositorydto.ContentScope, string, discussiondto.Filter) (discussiondto.Page, error)
		Get(context.Context, repositorydto.ContentScope, string, string) (discussionentity.Discussion, error)
		Create(context.Context, repositorydto.ContentScope, string, string, discussionentity.Content) (discussionentity.Discussion, error)
		RunUpdate(ctx context.Context, scope repositorydto.ContentScope, id string, update func(UpdateWork) (discussionentity.Discussion, error)) (discussionentity.Discussion, error)
		ListComments(context.Context, repositorydto.ContentScope, string, string, string) (discussiondto.CommentPage, error)
		CreateComment(context.Context, repositorydto.ContentScope, string, string, string, string) (discussionentity.Comment, error)
		UpdateComment(context.Context, repositorydto.ContentScope, string, string, string, string, int64) (discussionentity.Comment, error)
	}
)

type Access struct {
	Repositories Repositories
	Store        Store
}

func (s *Access) Scope(ctx context.Context, actor, repositoryID string) (repositorydto.ContentScope, error) {
	if s == nil || s.Store == nil || s.Repositories == nil {
		return repositorydto.ContentScope{}, ErrUnavailable
	}
	r, err := s.Repositories.ContentScope(ctx, actor, repositoryID)
	if errors.Is(err, repositoryentity.ErrNotFound) {
		return repositorydto.ContentScope{}, discussionentity.ErrNotFound
	}
	return r, err
}

type UpdateWork interface {
	CheckPermission(actor string, permission auth.RepositoryPermission) error
	Current() (discussionentity.Discussion, error)
	ValidateLabels([]string) error
	Save(actor string, previous, updated discussionentity.Discussion) error
}
