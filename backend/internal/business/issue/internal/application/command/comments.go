package command

import (
	"context"

	"github.com/963sup/line-mini-app-bot/internal/business/internal/creationkey"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

func (s *Operations) CreateComment(ctx context.Context, actor, repositoryID, id, key, body string) (issue.Comment, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return issue.Comment{}, err
	}
	if !repository.ValidResourceID(id) {
		return issue.Comment{}, issue.ErrNotFound
	}
	body, err = issueentity.NormalizeComment(body)
	if err != nil || !creationkey.Valid(key) {
		return issue.Comment{}, issue.ErrInput
	}
	return s.Store.CreateComment(ctx, r, actor, id, key, body)
}
