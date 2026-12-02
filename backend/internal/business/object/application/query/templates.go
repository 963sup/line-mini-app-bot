package query

import (
	"context"

	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectport "github.com/963sup/line-mini-app-bot/internal/business/object/application/port"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

func ListTemplates(ctx context.Context, store objectport.TemplateStore, r repositorydto.ContentScope, actor string, cursor string) (objectdto.TemplatePage, error) {
	if store == nil {
		return objectdto.TemplatePage{}, objectentity.ErrUnavailable
	}
	if len(cursor) > 1024 {
		return objectdto.TemplatePage{}, objectentity.ErrInput
	}
	return store.ListTemplates(ctx, r, actor, cursor)
}

func GetTemplate(ctx context.Context, store objectport.TemplateStore, r repositorydto.ContentScope, actor, id string) (objectdto.Template, error) {
	if store == nil {
		return objectdto.Template{}, objectentity.ErrUnavailable
	}
	if !repositoryentity.ValidID(id) {
		return objectdto.Template{}, objectentity.ErrNotFound
	}
	return store.GetTemplate(ctx, r, actor, id)
}

func ListPersonalTemplates(ctx context.Context, store objectport.PersonalTemplateStore, actor string, cursor string) (objectdto.TemplatePage, error) {
	if actor == "" || len(cursor) > 1024 {
		return objectdto.TemplatePage{}, objectentity.ErrInput
	}
	if store == nil {
		return objectdto.TemplatePage{}, objectentity.ErrUnavailable
	}
	return store.ListPersonalTemplates(ctx, actor, cursor)
}
