package application

import (
	"context"
	"errors"
	"regexp"

	labeldto "github.com/963sup/line-mini-app-bot/internal/business/label/application/dto"
	labelport "github.com/963sup/line-mini-app-bot/internal/business/label/application/port"
	labeldomain "github.com/963sup/line-mini-app-bot/internal/business/label/domain"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

var creationKey = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type Service struct {
	Repositories labelport.Repositories
	Store        labelport.Store
}

func (s *Service) scope(ctx context.Context, actor, id string) (repositorydto.ContentScope, error) {
	if s == nil || s.Repositories == nil || s.Store == nil {
		return repositorydto.ContentScope{}, labeldomain.ErrUnavailable
	}
	r, err := s.Repositories.ContentScope(ctx, actor, id)
	if errors.Is(err, repositoryentity.ErrNotFound) {
		return repositorydto.ContentScope{}, labeldomain.ErrNotFound
	}
	return r, err
}

func (s *Service) List(ctx context.Context, actor, id, cursor string) (labeldto.Page, error) {
	r, err := s.scope(ctx, actor, id)
	if err != nil {
		return labeldto.Page{}, err
	}
	if len(cursor) > 1024 {
		return labeldto.Page{}, labeldomain.ErrInput
	}
	return s.Store.ListLabels(ctx, r, actor, cursor)
}

func (s *Service) Create(ctx context.Context, actor, id, key, name string) (labeldomain.Label, error) {
	r, err := s.scope(ctx, actor, id)
	if err != nil {
		return labeldomain.Label{}, err
	}
	name, err = labeldomain.NormalizeName(name)
	if err != nil || !creationKey.MatchString(key) {
		return labeldomain.Label{}, labeldomain.ErrInput
	}
	return s.Store.CreateLabel(ctx, r, actor, key, name)
}

func (s *Service) Rename(ctx context.Context, actor, rid, id, expected, name string) (labeldomain.Label, error) {
	r, err := s.scope(ctx, actor, rid)
	if err != nil {
		return labeldomain.Label{}, err
	}
	name, err = labeldomain.NormalizeName(name)
	if err != nil || !repositoryentity.ValidID(id) {
		return labeldomain.Label{}, labeldomain.ErrInput
	}
	if original, e := labeldomain.NormalizeName(expected); e != nil || original != expected {
		return labeldomain.Label{}, labeldomain.ErrInput
	}
	return s.Store.RenameLabel(ctx, r, actor, id, expected, name)
}
