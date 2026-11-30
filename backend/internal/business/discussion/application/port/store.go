package port

import (
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	"context"
	"errors"

	"github.com/963sup/line-mini-app-bot/internal/business/discussion/application/dto"
	"github.com/963sup/line-mini-app-bot/internal/business/discussion/domain/entity"
)

var ErrUnavailable = errors.New("discussion storage unavailable")

type (
	Repositories interface {
		ContentScope(context.Context, string, string) (repositorydto.ContentScope, error)
	}
	Store interface {
		List(context.Context, repositorydto.ContentScope, string, dto.Filter) (dto.Page, error)
		Get(context.Context, repositorydto.ContentScope, string) (entity.Discussion, error)
		Create(context.Context, repositorydto.ContentScope, string, string, entity.Content) (entity.Discussion, error)
		RunUpdate(ctx context.Context, scope repositorydto.ContentScope, id string, update func(UpdateWork) (entity.Discussion, error)) (entity.Discussion, error)
		ListComments(context.Context, repositorydto.ContentScope, string, string, string) (dto.CommentPage, error)
		CreateComment(context.Context, repositorydto.ContentScope, string, string, string, string) (entity.Comment, error)
		UpdateComment(context.Context, repositorydto.ContentScope, string, string, string, string, int64) (entity.Comment, error)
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
	if errors.Is(err, repositoryDomainEntity.ErrNotFound) {
		return repositorydto.ContentScope{}, entity.ErrNotFound
	}
	return r, err
}

type UpdateWork interface {
	CheckRepository(actor string) error
	Current() (entity.Discussion, error)
	ValidateLabels([]string) error
	Save(actor string, previous, updated entity.Discussion) error
}
