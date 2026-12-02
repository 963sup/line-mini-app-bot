package application

import (
	"context"

	objectcommand "github.com/963sup/line-mini-app-bot/internal/business/object/application/command"
	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectport "github.com/963sup/line-mini-app-bot/internal/business/object/application/port"
	"github.com/963sup/line-mini-app-bot/internal/business/object/application/query"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/template"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

func (s *Service) templateTarget(ctx context.Context, actor, rid, id, key, parentID string) (repositorydto.ContentScope, error) {
	r, err := s.scope(ctx, actor, rid)
	if err != nil {
		return r, err
	}
	if !repositoryentity.ValidID(id) {
		return r, objectentity.ErrNotFound
	}
	if !objectcommand.ValidCreationKey(key) || (parentID != "" && !repositoryentity.ValidID(parentID)) {
		return r, objectentity.ErrInput
	}
	return r, nil
}

func (s *Service) CreateTemplate(ctx context.Context, actor, rid, key string, in objectdto.TemplateCreation) (objectdto.Template, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return objectdto.Template{}, e
	}
	return objectcommand.CreateTemplate(ctx, s.Templates, r, actor, key, in)
}

func (s *Service) ListTemplates(ctx context.Context, actor, rid, cursor string) (objectdto.TemplatePage, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return objectdto.TemplatePage{}, e
	}
	return query.ListTemplates(ctx, s.Templates, r, actor, cursor)
}

func (s *Service) GetTemplate(ctx context.Context, actor, rid, id string) (objectdto.Template, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return objectdto.Template{}, e
	}
	return query.GetTemplate(ctx, s.Templates, r, actor, id)
}

func (s *Service) InstantiateTemplate(ctx context.Context, actor, rid, id, key, parentID string, edits ...[]template.Node) (objectdto.TemplateInstance, error) {
	r, err := s.templateTarget(ctx, actor, rid, id, key, parentID)
	if err != nil {
		return objectdto.TemplateInstance{}, err
	}
	return objectcommand.InstantiateTemplate(ctx, s.Templates, r, actor, id, key, parentID, edits...)
}

func (s *Service) InstantiatePersonalTemplate(ctx context.Context, actor, rid, id, key, parentID string, edits []template.Node, versions ...int64) (objectdto.TemplateInstance, error) {
	r, err := s.templateTarget(ctx, actor, rid, id, key, parentID)
	if err != nil {
		return objectdto.TemplateInstance{}, err
	}
	return objectcommand.InstantiatePersonalTemplate(ctx, s.PersonalTemplates, r, actor, id, key, parentID, edits, versions...)
}

func (s *Service) CreatePersonalTemplate(ctx context.Context, actor, key string, in objectdto.TemplateCreation) (objectdto.Template, error) {
	var store objectport.PersonalTemplateStore
	if s != nil {
		store = s.PersonalTemplates
	}
	return objectcommand.CreatePersonalTemplate(ctx, store, actor, key, in)
}

func (s *Service) ListPersonalTemplates(ctx context.Context, actor, cursor string) (objectdto.TemplatePage, error) {
	var store objectport.PersonalTemplateStore
	if s != nil {
		store = s.PersonalTemplates
	}
	return query.ListPersonalTemplates(ctx, store, actor, cursor)
}
