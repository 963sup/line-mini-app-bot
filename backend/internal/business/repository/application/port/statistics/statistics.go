package statistics

import (
	"context"

	statsentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity/statistics"
)

type Store interface {
	Statistics(context.Context, string, string) (statsentity.Statistics, error)
}
