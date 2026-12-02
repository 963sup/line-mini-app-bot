package statistics

import (
	"context"

	repositoryApplicationPortStatistics "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/port/statistics"

	statsentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity/statistics"
)

type Service struct {
	Store repositoryApplicationPortStatistics.Store
}

func (s *Service) Get(ctx context.Context, actor, id string) (statsentity.Statistics, error) {
	if s == nil || s.Store == nil {
		return statsentity.Statistics{}, statsentity.ErrUnavailable
	}
	return s.Store.Statistics(ctx, actor, id)
}
