package port

import (
	"context"

	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	wikimodel "github.com/963sup/line-mini-app-bot/internal/business/wiki/domain"
)

type WriteTarget struct {
	ID, Actor, CreationKey string
}

type WriteState struct {
	ID                     string
	Current, FirstRevision *wikimodel.Page
}

type DecideWrite func(WriteState) (page wikimodel.Page, changed bool, err error)

type Repositories interface {
	Get(context.Context, string, string) (repositoryDomainEntity.Repository, error)
}

type Store interface {
	GetWiki(context.Context, repositoryDomainEntity.Repository, string) (wikimodel.Page, error)
	ListWiki(context.Context, repositoryDomainEntity.Repository, string, string, string) ([]wikimodel.Page, string, error)
	// WriteWiki decides against one transactional snapshot. It may retry the
	// decision and must commit the page, title reservation, and revision together.
	WriteWiki(context.Context, repositoryDomainEntity.Repository, WriteTarget, DecideWrite) (wikimodel.Page, error)
}
