package port

import (
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	"context"
	"errors"

	"github.com/963sup/line-mini-app-bot/internal/business/issue/application/dto"
	"github.com/963sup/line-mini-app-bot/internal/business/issue/domain/entity"
)

var ErrUnavailable = errors.New("issue storage unavailable")

type (
	Repositories interface {
		ContentScope(context.Context, string, string) (repositorydto.ContentScope, error)
	}
	Store interface {
		List(context.Context, repositorydto.ContentScope, string, dto.Filter) (dto.Page, error)
		Get(context.Context, repositorydto.ContentScope, string) (entity.Issue, error)
		Create(context.Context, repositorydto.ContentScope, string, string, entity.Content) (entity.Issue, error)
		RunUpdate(ctx context.Context, scope repositorydto.ContentScope, id string, update func(UpdateWork) (entity.Issue, error)) (entity.Issue, error)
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
	Current() (entity.Issue, error)
	ValidateLabels([]string) error
	ValidateMilestone(string) error
	Save(actor string, previous, updated entity.Issue) error
}
