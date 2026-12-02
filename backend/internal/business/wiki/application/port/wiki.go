package port

import (
	"context"

	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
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
	ContentScope(context.Context, string, string) (repositorydto.ContentScope, error)
}

type Store interface {
	GetWiki(context.Context, repositorydto.ContentScope, string, string) (wikimodel.Page, error)
	ListWiki(context.Context, repositorydto.ContentScope, string, string, string) ([]wikimodel.Page, string, error)
	// WriteWiki decides against one transactional snapshot. It may retry the
	// decision and must commit the page, title reservation, and revision together.
	WriteWiki(context.Context, repositorydto.ContentScope, WriteTarget, DecideWrite) (wikimodel.Page, error)
}
