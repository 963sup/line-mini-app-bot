package space

import (
	"context"

	spacedto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto/space"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	spaceentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity/space"
)

type Repositories interface {
	Get(context.Context, string, string) (repositoryentity.Repository, error)
}

type Store interface {
	List(context.Context, repositoryentity.Repository, string, string) (spacedto.Page, error)
	Get(context.Context, repositoryentity.Repository, string, string) (spaceentity.Space, error)
	Create(context.Context, repositoryentity.Repository, string, string, string) (spaceentity.Space, error)
}
