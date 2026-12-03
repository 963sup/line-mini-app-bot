package firestore

import (
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"

	statsentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity/statistics"
)

import (
	"context"
	"strings"
	"time"

	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	identity "github.com/963sup/line-mini-app-bot/internal/business/identity"

	"cloud.google.com/go/firestore"
)

func (s *Store) Statistics(ctx context.Context, actor, id string) (result statsentity.Statistics, err error) {
	if !s.ready() || s.CountIssues == nil || s.CountDiscussions == nil || s.CountProjects == nil || s.CountMilestones == nil {
		return result, statsentity.ErrUnavailable
	}
	if !repositoryentity.ValidID(id) || !identity.ValidUserID(actor) {
		return result, statsentity.ErrNotFound
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = statsentity.Statistics{}
		r, err := decode(tx.Get(s.repositoryRef(id)))
		if err == repositoryentity.ErrNotFound {
			return statsentity.ErrNotFound
		}
		if err != nil {
			return err
		}
		if !r.ReadableState() {
			return statsentity.ErrNotFound
		}
		_, permissions, err := s.repositoryPermissions(tx, r, actor)
		if err != nil {
			return err
		}
		if !permissions.Allows(auth.ViewRepository) {
			return statsentity.ErrNotFound
		}
		parent := s.repositoryRef(r.ID)
		issues, err := s.CountIssues(tx, parent)
		if err != nil {
			return err
		}
		result.OpenIssues, result.InProgressIssues, result.CompletedIssues = issues.Open, issues.InProgress, issues.Completed
		result.TotalOpenIssues = issues.Open + issues.InProgress
		result.Discussions, err = s.CountDiscussions(tx, parent)
		if err != nil {
			return err
		}
		result.Projects, result.LinkedProjects, err = s.CountProjects(tx, actor, strings.ToLower(string(r.OwnerType)), r.OwnerID, r.ID)
		if err != nil {
			return err
		}
		result.Milestones, err = s.CountMilestones(tx, parent)
		return err
	}, firestore.ReadOnly)
	if err != nil {
		return statsentity.Statistics{}, err
	}
	result.ObservedAt = time.Now().UTC()
	return result, nil
}
