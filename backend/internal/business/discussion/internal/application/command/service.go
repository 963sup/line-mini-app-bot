package command

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/discussion"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

import (
	"context"
	"regexp"
	"time"

	discussionport "github.com/963sup/line-mini-app-bot/internal/business/discussion/internal/application/port"
	discussionentity "github.com/963sup/line-mini-app-bot/internal/business/discussion/internal/domain/entity"
)

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type Service struct{ discussionport.Access }

func (s *Service) Create(ctx context.Context, actorID, repositoryID, idempotencyKey string, content discussion.Content) (discussion.Discussion, error) {
	repo, err := s.Scope(ctx, actorID, repositoryID)
	if err != nil {
		return discussion.Discussion{}, err
	}
	content, err = discussionentity.Normalize(content)
	if err != nil || !creationKey.MatchString(idempotencyKey) {
		return discussion.Discussion{}, discussion.ErrInput
	}
	return s.Store.Create(ctx, repo, actorID, idempotencyKey, content)
}

func (s *Service) Update(ctx context.Context, actor, repositoryID, id string, input discussion.Update) (discussion.Discussion, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussion.Discussion{}, err
	}
	if !repository.ValidResourceID(id) {
		return discussion.Discussion{}, discussion.ErrNotFound
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	return s.Store.RunUpdate(ctx, r, actor, id, func(work discussionport.UpdateWork) (discussion.Discussion, error) {
		permission := auth.EditOwnRepositoryContent
		if input.LabelIDs != nil {
			permission = auth.TriageIssues
		}
		if err := work.CheckPermission(actor, permission); err != nil {
			return discussion.Discussion{}, err
		}
		current, err := work.Current()
		if err != nil {
			return discussion.Discussion{}, err
		}
		updated, err := discussionentity.ApplyUpdate(current, actor, input)
		if err != nil || updated.Version == current.Version {
			return updated, err
		}
		if len(updated.LabelIDs) > 0 {
			if err := work.ValidateLabels(updated.LabelIDs); err != nil {
				return discussion.Discussion{}, err
			}
		}
		updated.UpdatedAt = now
		if now.Before(current.UpdatedAt) {
			updated.UpdatedAt = current.UpdatedAt
		}
		return updated, work.Save(actor, current, updated)
	})
}

func (s *Service) CreateComment(ctx context.Context, actor, repositoryID, id, key, body string) (discussion.Comment, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussion.Comment{}, err
	}
	if !repository.ValidResourceID(id) {
		return discussion.Comment{}, discussion.ErrNotFound
	}
	body, err = discussionentity.NormalizeComment(body)
	if err != nil || !creationKey.MatchString(key) {
		return discussion.Comment{}, discussion.ErrInput
	}
	return s.Store.CreateComment(ctx, r, actor, id, key, body)
}

func (s *Service) UpdateComment(ctx context.Context, actor, repositoryID, id, commentID, body string, version int64) (discussion.Comment, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussion.Comment{}, err
	}
	if !repository.ValidResourceID(id) || !repository.ValidResourceID(commentID) {
		return discussion.Comment{}, discussion.ErrNotFound
	}
	return s.Store.UpdateComment(ctx, r, actor, id, commentID, body, version)
}
