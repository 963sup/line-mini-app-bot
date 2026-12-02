package command

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	"context"
	"regexp"
	"time"

	issueport "github.com/963sup/line-mini-app-bot/internal/business/issue/application/port"
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/domain/entity"
)

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type Operations struct{ issueport.Access }

func (s *Operations) Create(ctx context.Context, actorID, repositoryID, idempotencyKey string, content issueentity.Content) (issueentity.Issue, error) {
	repo, err := s.Scope(ctx, actorID, repositoryID)
	if err != nil {
		return issueentity.Issue{}, err
	}
	content, err = issueentity.Normalize(content)
	if err != nil || !creationKey.MatchString(idempotencyKey) {
		return issueentity.Issue{}, issueentity.ErrInput
	}
	return s.Store.Create(ctx, repo, actorID, idempotencyKey, content)
}

func (s *Operations) Update(ctx context.Context, actor, repositoryID, id string, input issueentity.Update) (issueentity.Issue, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return issueentity.Issue{}, err
	}
	if !repositoryentity.ValidID(id) {
		return issueentity.Issue{}, issueentity.ErrNotFound
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	return s.Store.RunUpdate(ctx, r, id, func(work issueport.UpdateWork) (issueentity.Issue, error) {
		if err := work.CheckPermission(actor, auth.ViewRepository); err != nil {
			return issueentity.Issue{}, err
		}
		current, err := work.Current()
		if err != nil {
			return issueentity.Issue{}, err
		}
		assigning := input.AssigneeID != nil && *input.AssigneeID != current.AssigneeID
		triage := input.RequiresTriage(current, actor)
		if triage {
			if err := work.CheckPermission(actor, auth.TriageIssues); err != nil {
				return issueentity.Issue{}, err
			}
		}
		updated, err := issueentity.ApplyAuthorizedUpdate(current, actor, input, triage)
		if err != nil || updated.Version == current.Version {
			return updated, err
		}
		if assigning && updated.AssigneeID != "" {
			if err := work.CheckPermission(updated.AssigneeID, auth.ViewRepository); err != nil {
				return issueentity.Issue{}, err
			}
		}
		if len(updated.LabelIDs) > 0 {
			if err := work.ValidateLabels(updated.LabelIDs); err != nil {
				return issueentity.Issue{}, err
			}
		}
		if updated.MilestoneID != "" {
			if err := work.ValidateMilestone(updated.MilestoneID); err != nil {
				return issueentity.Issue{}, err
			}
		}
		updated.UpdatedAt = now
		if now.Before(current.UpdatedAt) {
			updated.UpdatedAt = current.UpdatedAt
		}
		return updated, work.Save(actor, current, updated)
	})
}
