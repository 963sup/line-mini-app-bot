package command

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	"context"
	"regexp"
	"time"

	discussionport "github.com/963sup/line-mini-app-bot/internal/business/discussion/application/port"
	discussionentity "github.com/963sup/line-mini-app-bot/internal/business/discussion/domain/entity"
)

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type Service struct{ discussionport.Access }

func (s *Service) Create(ctx context.Context, actorID, repositoryID, idempotencyKey string, content discussionentity.Content) (discussionentity.Discussion, error) {
	repo, err := s.Scope(ctx, actorID, repositoryID)
	if err != nil {
		return discussionentity.Discussion{}, err
	}
	content, err = discussionentity.Normalize(content)
	if err != nil || !creationKey.MatchString(idempotencyKey) {
		return discussionentity.Discussion{}, discussionentity.ErrInput
	}
	return s.Store.Create(ctx, repo, actorID, idempotencyKey, content)
}

func (s *Service) Update(ctx context.Context, actor, repositoryID, id string, input discussionentity.Update) (discussionentity.Discussion, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussionentity.Discussion{}, err
	}
	if !repositoryentity.ValidID(id) {
		return discussionentity.Discussion{}, discussionentity.ErrNotFound
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	return s.Store.RunUpdate(ctx, r, id, func(work discussionport.UpdateWork) (discussionentity.Discussion, error) {
		permission := auth.ViewRepository
		if input.LabelIDs != nil {
			permission = auth.TriageIssues
		}
		if err := work.CheckPermission(actor, permission); err != nil {
			return discussionentity.Discussion{}, err
		}
		current, err := work.Current()
		if err != nil {
			return discussionentity.Discussion{}, err
		}
		updated, err := discussionentity.ApplyUpdate(current, actor, input)
		if err != nil || updated.Version == current.Version {
			return updated, err
		}
		if len(updated.LabelIDs) > 0 {
			if err := work.ValidateLabels(updated.LabelIDs); err != nil {
				return discussionentity.Discussion{}, err
			}
		}
		updated.UpdatedAt = now
		if now.Before(current.UpdatedAt) {
			updated.UpdatedAt = current.UpdatedAt
		}
		return updated, work.Save(actor, current, updated)
	})
}

func (s *Service) CreateComment(ctx context.Context, actor, repositoryID, id, key, body string) (discussionentity.Comment, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussionentity.Comment{}, err
	}
	if !repositoryentity.ValidID(id) {
		return discussionentity.Comment{}, discussionentity.ErrNotFound
	}
	body, err = discussionentity.NormalizeComment(body)
	if err != nil || !creationKey.MatchString(key) {
		return discussionentity.Comment{}, discussionentity.ErrInput
	}
	return s.Store.CreateComment(ctx, r, actor, id, key, body)
}

func (s *Service) UpdateComment(ctx context.Context, actor, repositoryID, id, commentID, body string, version int64) (discussionentity.Comment, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return discussionentity.Comment{}, err
	}
	if !repositoryentity.ValidID(id) || !repositoryentity.ValidID(commentID) {
		return discussionentity.Comment{}, discussionentity.ErrNotFound
	}
	return s.Store.UpdateComment(ctx, r, actor, id, commentID, body, version)
}
