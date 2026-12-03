package command

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

import (
	"context"
	"regexp"
	"slices"
	"time"

	issueport "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/application/port"
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/domain/entity"
)

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type Operations struct{ issueport.Access }

func (s *Operations) Create(ctx context.Context, actorID, repositoryID, idempotencyKey string, content issue.Content) (issue.Issue, error) {
	repo, err := s.Scope(ctx, actorID, repositoryID)
	if err != nil {
		return issue.Issue{}, err
	}
	content, err = issueentity.Normalize(content)
	if err != nil || !creationKey.MatchString(idempotencyKey) {
		return issue.Issue{}, issue.ErrInput
	}
	return s.Store.Create(ctx, repo, actorID, idempotencyKey, content)
}

func (s *Operations) Update(ctx context.Context, actor, repositoryID, id string, input issue.Update) (issue.Issue, error) {
	r, err := s.Scope(ctx, actor, repositoryID)
	if err != nil {
		return issue.Issue{}, err
	}
	if !repository.ValidResourceID(id) {
		return issue.Issue{}, issue.ErrNotFound
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	return s.Store.RunUpdate(ctx, r, actor, id, func(work issueport.UpdateWork) (issue.Issue, error) {
		if err := work.CheckPermission(actor, auth.EditOwnRepositoryContent); err != nil {
			return issue.Issue{}, err
		}
		current, err := work.Current()
		if err != nil {
			return issue.Issue{}, err
		}
		triage := issueentity.RequiresTriage(input, current, actor)
		if triage {
			if err := work.CheckPermission(actor, auth.TriageIssues); err != nil {
				return issue.Issue{}, err
			}
		}
		updated, err := issueentity.ApplyAuthorizedUpdate(current, actor, input, triage)
		if err != nil || updated.Version == current.Version {
			return updated, err
		}
		for _, target := range updated.AssigneeIDs {
			if slices.Contains(current.AssigneeIDs, target) {
				continue
			}
			if err := work.CheckAssignee(actor, target); err != nil {
				return issue.Issue{}, err
			}
		}
		if len(updated.LabelIDs) > 0 {
			if err := work.ValidateLabels(updated.LabelIDs); err != nil {
				return issue.Issue{}, err
			}
		}
		if updated.MilestoneID != "" {
			if err := work.ValidateMilestone(updated.MilestoneID); err != nil {
				return issue.Issue{}, err
			}
		}
		updated.UpdatedAt = now
		if now.Before(current.UpdatedAt) {
			updated.UpdatedAt = current.UpdatedAt
		}
		return updated, work.Save(actor, current, updated)
	})
}
