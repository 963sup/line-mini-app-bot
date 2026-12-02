package port

import (
	"context"

	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	wikimodel "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/domain"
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
	ContentScope(context.Context, string, string) (repository.ContentScope, error)
}

type Store interface {
	GetWiki(context.Context, repository.ContentScope, string, string) (wikimodel.Page, error)
	ListWiki(context.Context, repository.ContentScope, string, string, string) ([]wikimodel.Page, string, error)
	// WriteWiki decides against one transactional snapshot. It may retry the
	// decision and must commit the page, title reservation, and revision together.
	WriteWiki(context.Context, repository.ContentScope, WriteTarget, DecideWrite) (wikimodel.Page, error)
}
