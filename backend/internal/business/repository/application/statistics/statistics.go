package statistics

import (
	"context"
	"errors"

	repositoryApplicationPortStatistics "github.com/963sup/line-mini-app-bot/internal/business/repository/application/port/statistics"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	statsentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity/statistics"
)

type Service struct {
	Repositories repositoryApplicationPortStatistics.Repositories
	Store        repositoryApplicationPortStatistics.Store
}

func (s *Service) Get(ctx context.Context, actor, id string) (statsentity.Statistics, error) {
	if s == nil || s.Repositories == nil || s.Store == nil {
		return statsentity.Statistics{}, statsentity.ErrUnavailable
	}
	r, e := s.Repositories.Get(ctx, actor, id)
	if errors.Is(e, repositoryentity.ErrNotFound) {
		return statsentity.Statistics{}, statsentity.ErrNotFound
	}
	if e != nil {
		return statsentity.Statistics{}, e
	}
	return s.Store.Statistics(ctx, r)
}
