package application

import (
	"context"
	"errors"
	"regexp"

	labeldto "github.com/963sup/line-mini-app-bot/internal/business/label/application/dto"
	labelport "github.com/963sup/line-mini-app-bot/internal/business/label/application/port"
	labelmodel "github.com/963sup/line-mini-app-bot/internal/business/label/domain"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type Service struct {
	Repositories labelport.Repositories
	Store        labelport.Store
}

func (s *Service) scope(ctx context.Context, actor, id string) (repositorydto.ContentScope, error) {
	if s == nil || s.Repositories == nil || s.Store == nil {
		return repositorydto.ContentScope{}, labelmodel.ErrUnavailable
	}
	r, err := s.Repositories.ContentScope(ctx, actor, id)
	if errors.Is(err, repositoryDomainEntity.ErrNotFound) {
		return repositorydto.ContentScope{}, labelmodel.ErrNotFound
	}
	return r, err
}

func (s *Service) List(ctx context.Context, actor, id, cursor string) (labeldto.Page, error) {
	r, err := s.scope(ctx, actor, id)
	if err != nil {
		return labeldto.Page{}, err
	}
	if len(cursor) > 1024 {
		return labeldto.Page{}, labelmodel.ErrInput
	}
	return s.Store.ListLabels(ctx, r, actor, cursor)
}

func (s *Service) Create(ctx context.Context, actor, id, key, name string) (labelmodel.Label, error) {
	r, err := s.scope(ctx, actor, id)
	if err != nil {
		return labelmodel.Label{}, err
	}
	name, err = labelmodel.NormalizeName(name)
	if err != nil || !creationKey.MatchString(key) {
		return labelmodel.Label{}, labelmodel.ErrInput
	}
	return s.Store.CreateLabel(ctx, r, actor, key, name)
}

func (s *Service) Rename(ctx context.Context, actor, rid, id, expected, name string) (labelmodel.Label, error) {
	r, err := s.scope(ctx, actor, rid)
	if err != nil {
		return labelmodel.Label{}, err
	}
	name, err = labelmodel.NormalizeName(name)
	if err != nil || !repositoryDomainEntity.ValidID(id) {
		return labelmodel.Label{}, labelmodel.ErrInput
	}
	if original, e := labelmodel.NormalizeName(expected); e != nil || original != expected {
		return labelmodel.Label{}, labelmodel.ErrInput
	}
	return s.Store.RenameLabel(ctx, r, actor, id, expected, name)
}
