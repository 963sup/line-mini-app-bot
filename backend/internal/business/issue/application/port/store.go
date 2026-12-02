package port

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	"context"
	"errors"

	issuedto "github.com/963sup/line-mini-app-bot/internal/business/issue/application/dto"
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/domain/entity"
)

var ErrUnavailable = errors.New("issue storage unavailable")

type (
	Repositories interface {
		ContentScope(context.Context, string, string) (repositorydto.ContentScope, error)
	}
	Store interface {
		List(context.Context, repositorydto.ContentScope, string, issuedto.Filter) (issuedto.Page, error)
		Get(context.Context, repositorydto.ContentScope, string, string) (issueentity.Issue, error)
		Create(context.Context, repositorydto.ContentScope, string, string, issueentity.Content) (issueentity.Issue, error)
		RunUpdate(ctx context.Context, scope repositorydto.ContentScope, id string, update func(UpdateWork) (issueentity.Issue, error)) (issueentity.Issue, error)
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
		return repositorydto.ContentScope{}, issueentity.ErrNotFound
	}
	return r, err
}

type UpdateWork interface {
	CheckPermission(actor string, permission auth.RepositoryPermission) error
	Current() (issueentity.Issue, error)
	ValidateLabels([]string) error
	ValidateMilestone(string) error
	Save(actor string, previous, updated issueentity.Issue) error
}
