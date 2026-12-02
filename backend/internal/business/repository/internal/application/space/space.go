package space

import (
	"context"
	"errors"
	"regexp"

	spacedto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto/space"
	spaceport "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/port/space"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	spaceentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity/space"
)

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type Service struct {
	Repositories spaceport.Repositories
	Store        spaceport.Store
}

func (s *Service) scope(ctx context.Context, actor, rid string) (repositoryentity.Repository, error) {
	if s == nil || s.Repositories == nil || s.Store == nil {
		return repositoryentity.Repository{}, spaceentity.ErrUnavailable
	}
	if actor == "" || !repositoryentity.ValidID(rid) {
		return repositoryentity.Repository{}, spaceentity.ErrNotFound
	}
	r, e := s.Repositories.Get(ctx, actor, rid)
	if errors.Is(e, repositoryentity.ErrNotFound) {
		return repositoryentity.Repository{}, spaceentity.ErrNotFound
	}
	if e != nil {
		return repositoryentity.Repository{}, e
	}
	if r.ID != rid || r.Status != "ACTIVE" || !repositoryentity.ValidTypedOwner(r.OwnerType, r.OwnerID) {
		return repositoryentity.Repository{}, spaceentity.ErrNotFound
	}
	return r, nil
}

func (s *Service) List(ctx context.Context, actor, rid, cursor string) (spacedto.Page, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return spacedto.Page{}, e
	}
	if len(cursor) > 1024 {
		return spacedto.Page{}, spaceentity.ErrInput
	}
	return s.Store.List(ctx, r, actor, cursor)
}

func (s *Service) Get(ctx context.Context, actor, rid, id string) (spaceentity.Space, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return spaceentity.Space{}, e
	}
	if !repositoryentity.ValidID(id) {
		return spaceentity.Space{}, spaceentity.ErrNotFound
	}
	return s.Store.Get(ctx, r, actor, id)
}

func (s *Service) Create(ctx context.Context, actor, rid, key, name string) (spaceentity.Space, error) {
	r, e := s.scope(ctx, actor, rid)
	if e != nil {
		return spaceentity.Space{}, e
	}
	name, e = spaceentity.NormalizeName(name)
	if e != nil || !creationKey.MatchString(key) {
		return spaceentity.Space{}, spaceentity.ErrInput
	}
	return s.Store.Create(ctx, r, actor, key, name)
}
