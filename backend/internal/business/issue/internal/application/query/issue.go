package query

import (
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

import (
	"context"
	"strings"
	"unicode/utf8"

	issueport "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/application/port"

	issuepolicy "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/domain/policy"
)

type Operations struct{ issueport.Access }

func (s *Operations) List(ctx context.Context, actor, repositoryID string, filter issue.Filter) (issue.Page, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return issue.Page{}, err
	}
	filter.Query = strings.TrimSpace(filter.Query)
	if len(filter.Cursor) > 1024 || utf8.RuneCountInString(filter.Query) > 120 || (filter.State != "" && !issuepolicy.ValidState(filter.State)) {
		return issue.Page{}, issue.ErrInput
	}
	return s.Store.List(ctx, r, actor, filter)
}

func (s *Operations) Get(ctx context.Context, actor, repositoryID, id string) (issue.Issue, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return issue.Issue{}, err
	}
	if !repository.ValidResourceID(id) {
		return issue.Issue{}, issue.ErrNotFound
	}
	return s.Store.Get(ctx, r, actor, id)
}
