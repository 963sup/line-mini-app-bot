package query

import (
	"context"

	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectport "github.com/963sup/line-mini-app-bot/internal/business/object/application/port"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

func List(ctx context.Context, store objectport.Store, r repositorydto.ContentScope, actor string, cursor string, parent ...string) (objectdto.Page, error) {
	if len(cursor) > 1024 || (len(parent) > 0 && parent[0] != "" && !repositoryentity.ValidID(parent[0])) {
		return objectdto.Page{}, objectentity.ErrInput
	}
	return store.List(ctx, r, actor, cursor, parent...)
}

func Get(ctx context.Context, store objectport.Store, r repositorydto.ContentScope, actor, id string) (objectentity.Object, error) {
	if !repositoryentity.ValidID(id) {
		return objectentity.Object{}, objectentity.ErrNotFound
	}
	return store.Get(ctx, r, actor, id)
}

func ListQuantityChanges(ctx context.Context, history objectport.QuantityHistory, r repositorydto.ContentScope, actor string, cursor string) (objectdto.QuantityChangePage, error) {
	if len(cursor) > 1024 {
		return objectdto.QuantityChangePage{}, objectentity.ErrInput
	}
	if history == nil {
		return objectdto.QuantityChangePage{}, objectentity.ErrUnavailable
	}
	return history.ListQuantityChanges(ctx, r, actor, cursor)
}
