package application

import (
	"context"
	"errors"

	objectcommand "github.com/963sup/line-mini-app-bot/internal/business/object/application/command"
	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectport "github.com/963sup/line-mini-app-bot/internal/business/object/application/port"
	"github.com/963sup/line-mini-app-bot/internal/business/object/application/query"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type Service struct {
	QuantityHistory   objectport.QuantityHistory
	TemplatePreparer  TemplatePreparer
	Templates         objectport.TemplateStore
	PersonalTemplates objectport.PersonalTemplateStore
	CandidatePreparer objectport.CandidatePreparer
	Repositories      objectport.Repositories
	Store             objectport.Store
}

func (s *Service) scope(ctx context.Context, actor, id string) (repositorydto.ContentScope, error) {
	if s == nil || s.Store == nil || s.Repositories == nil {
		return repositorydto.ContentScope{}, objectentity.ErrUnavailable
	}
	if actor == "" || !repositoryentity.ValidID(id) {
		return repositorydto.ContentScope{}, objectentity.ErrNotFound
	}
	r, err := s.Repositories.ContentScope(ctx, actor, id)
	if errors.Is(err, repositoryentity.ErrNotFound) {
		return repositorydto.ContentScope{}, objectentity.ErrNotFound
	}
	if err != nil {
		return repositorydto.ContentScope{}, err
	}
	// The repository reader checks lifecycle, typed ownership and current access.
	if r.ID != id || !repositoryentity.ValidOwnerID(r.OwnerID) {
		return repositorydto.ContentScope{}, objectentity.ErrNotFound
	}
	return r, nil
}

func (s *Service) ExtractCandidates(ctx context.Context, actor, repositoryID string, document objectdto.Document) (objectdto.CandidateResult, error) {
	if _, err := s.scope(ctx, actor, repositoryID); err != nil {
		return objectdto.CandidateResult{}, err
	}
	if s.CandidatePreparer == nil {
		return objectdto.CandidateResult{}, objectentity.ErrUnavailable
	}
	return s.CandidatePreparer.PrepareCandidates(ctx, actor, repositoryID, document)
}

func (s *Service) List(ctx context.Context, actor, id, cursor string, parent ...string) (objectdto.Page, error) {
	r, e := s.scope(ctx, actor, id)
	if e != nil {
		return objectdto.Page{}, e
	}
	return query.List(ctx, s.Store, r, actor, cursor, parent...)
}

func (s *Service) Get(ctx context.Context, actor, rid, id string) (objectentity.Object, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return objectentity.Object{}, e
	}
	return query.Get(ctx, s.Store, r, actor, id)
}

func (s *Service) Create(ctx context.Context, actor, rid, key string, c objectentity.Content) (objectentity.Object, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return objectentity.Object{}, e
	}
	return objectcommand.Create(ctx, s.Store, r, actor, key, c)
}

func (s *Service) Update(ctx context.Context, actor, rid, id string, u objectentity.Update) (objectentity.Object, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return objectentity.Object{}, e
	}
	return objectcommand.Update(ctx, s.Store, r, actor, id, u)
}

func (s *Service) ListQuantityChanges(ctx context.Context, actor, rid, cursor string) (objectdto.QuantityChangePage, error) {
	r, err := s.scope(ctx, actor, rid)
	if err != nil {
		return objectdto.QuantityChangePage{}, err
	}
	return query.ListQuantityChanges(ctx, s.QuantityHistory, r, actor, cursor)
}
