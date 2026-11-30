package firestore

import (
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"

	repositoryDomainEntityStatistics "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity/statistics"
)

import (
	"context"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
)

func (s *Store) Statistics(ctx context.Context, r repositoryentity.Repository) (result repositoryDomainEntityStatistics.Statistics, err error) {
	if !s.ready() || s.CountIssues == nil || s.CountDiscussions == nil || s.CountProjects == nil || s.CountMilestones == nil {
		return result, repositoryDomainEntityStatistics.ErrUnavailable
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = repositoryDomainEntityStatistics.Statistics{}
		if e := s.checkActiveRepository(tx, r); e != nil {
			return e
		}
		parent := s.repositoryRef(r.ID)
		issues, err := s.CountIssues(func(q firestore.Query) *firestore.DocumentIterator { return tx.Documents(q) }, parent, "")
		if err != nil {
			return err
		}
		result.OpenIssues, result.InProgressIssues, result.CompletedIssues = issues.Open, issues.InProgress, issues.Completed
		result.Discussions, err = s.CountDiscussions(tx, parent)
		if err != nil {
			return err
		}
		result.Projects, err = s.CountProjects(tx, strings.ToLower(string(r.OwnerType)), r.OwnerID, r.ID)
		if err != nil {
			return err
		}
		result.Milestones, err = s.CountMilestones(tx, parent)
		return err
	}, firestore.ReadOnly)
	if err != nil {
		return repositoryDomainEntityStatistics.Statistics{}, err
	}
	result.ObservedAt = time.Now().UTC()
	return result, nil
}

func (s *Store) checkActiveRepository(tx *firestore.Transaction, r repositoryentity.Repository) error {
	snap, e := tx.Get(s.repositoryRef(r.ID))
	if status.Code(e) == codes.NotFound {
		return repositoryDomainEntityStatistics.ErrNotFound
	}
	if e != nil {
		return e
	}
	var d struct {
		ID      string `firestore:"id"`
		OwnerID string `firestore:"ownerId"`
		Status  string `firestore:"status"`
	}
	if e := snap.DataTo(&d); e != nil {
		return e
	}
	if !r.MatchesActive(d.ID, d.OwnerID, d.Status) {
		return repositoryDomainEntityStatistics.ErrNotFound
	}
	return nil
}
