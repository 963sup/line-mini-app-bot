package query

import (
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	"context"
	"strings"
	"unicode/utf8"

	issuedto "github.com/963sup/line-mini-app-bot/internal/business/issue/application/dto"
	issueport "github.com/963sup/line-mini-app-bot/internal/business/issue/application/port"
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/domain/entity"
	issuepolicy "github.com/963sup/line-mini-app-bot/internal/business/issue/domain/policy"
)

type Operations struct{ issueport.Access }

func (s *Operations) List(ctx context.Context, actor, repositoryID string, filter issuedto.Filter) (issuedto.Page, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return issuedto.Page{}, err
	}
	filter.Query = strings.TrimSpace(filter.Query)
	if len(filter.Cursor) > 1024 || utf8.RuneCountInString(filter.Query) > 120 || (filter.State != "" && !issuepolicy.ValidState(filter.State)) {
		return issuedto.Page{}, issueentity.ErrInput
	}
	return s.Store.List(ctx, r, actor, filter)
}

func (s *Operations) Get(ctx context.Context, actor, repositoryID, id string) (issueentity.Issue, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return issueentity.Issue{}, err
	}
	if !repositoryentity.ValidID(id) {
		return issueentity.Issue{}, issueentity.ErrNotFound
	}
	return s.Store.Get(ctx, r, actor, id)
}
