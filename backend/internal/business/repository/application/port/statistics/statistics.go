package statistics

import (
	"context"

	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	statsentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity/statistics"
)

type Repositories interface {
	Get(context.Context, string, string) (repositoryentity.Repository, error)
}

type Store interface {
	Statistics(context.Context, repositoryentity.Repository) (statsentity.Statistics, error)
}
