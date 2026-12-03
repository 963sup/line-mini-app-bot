package port

import (
	"context"
	"errors"

	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

var ErrUnavailable = errors.New("issue storage unavailable")

type (
	Repositories interface {
		ContentScope(context.Context, string, string) (repository.ContentScope, error)
	}
	Store interface {
		ListComments(context.Context, repository.ContentScope, string, string, string) (issue.CommentPage, error)
		CreateComment(context.Context, repository.ContentScope, string, string, string, string) (issue.Comment, error)
		List(context.Context, repository.ContentScope, string, issue.Filter) (issue.Page, error)
		Get(context.Context, repository.ContentScope, string, string) (issue.Issue, error)
		Create(context.Context, repository.ContentScope, string, string, issue.Content) (issue.Issue, error)
		RunUpdate(ctx context.Context, scope repository.ContentScope, actor, id string, update func(UpdateWork) (issue.Issue, error)) (issue.Issue, error)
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
		return repository.ContentScope{}, issue.ErrNotFound
	}
	return r, err
}

type UpdateWork interface {
	CheckPermission(actor string, permission auth.RepositoryPermission) error
	CheckAssignee(actor, target string) error
	Current() (issue.Issue, error)
	ValidateLabels([]string) error
	ValidateMilestone(string) error
	Save(actor string, previous, updated issue.Issue) error
}
