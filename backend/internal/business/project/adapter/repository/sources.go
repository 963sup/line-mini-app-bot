package repository

import (
	"context"
	"errors"
	"strings"

	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/domain/entity"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type Sources struct {
	Repositories *repoapp.Service
}

func (s Sources) Authorize(ctx context.Context, actor, id, expectedKind, expectedOwnerID string) (projectDomainEntity.Source, error) {
	if s.Repositories == nil {
		return projectDomainEntity.Source{}, projectDomainEntity.ErrUnavailable
	}
	r, e := s.Repositories.Get(ctx, actor, id)
	if errors.Is(e, repositoryentity.ErrNotFound) {
		return projectDomainEntity.Source{}, projectDomainEntity.ErrNotFound
	}
	if e != nil {
		return projectDomainEntity.Source{}, e
	}
	if expectedOwnerID != "" && (r.OwnerID != expectedOwnerID || strings.ToLower(string(r.OwnerType)) != expectedKind) {
		return projectDomainEntity.Source{}, projectDomainEntity.ErrNotFound
	}
	return projectDomainEntity.Source{ID: r.ID, OwnerType: strings.ToLower(string(r.OwnerType)), OwnerID: r.OwnerID}, nil
}
