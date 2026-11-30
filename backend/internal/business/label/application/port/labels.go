package port

import (
	"context"

	labeldto "github.com/963sup/line-mini-app-bot/internal/business/label/application/dto"
	labelmodel "github.com/963sup/line-mini-app-bot/internal/business/label/domain"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type Repositories interface {
	Get(context.Context, string, string) (repositoryDomainEntity.Repository, error)
}

type Store interface {
	ListLabels(context.Context, repositoryDomainEntity.Repository, string, string) (labeldto.Page, error)
	RenameLabel(context.Context, repositoryDomainEntity.Repository, string, string, string, string) (labelmodel.Label, error)
	CreateLabel(context.Context, repositoryDomainEntity.Repository, string, string, string) (labelmodel.Label, error)
}
