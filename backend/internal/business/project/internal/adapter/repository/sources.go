package repository

import (
	"context"
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"

	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

type Sources struct {
	Lookup func(ctx context.Context, actor, id string) (referenceID, ownerType, ownerID string, found bool, err error)
}

func (s Sources) Authorize(ctx context.Context, actor, id, expectedKind, expectedOwnerID string) (projectDomainEntity.Source, error) {
	if s.Lookup == nil {
		return projectDomainEntity.Source{}, projectDomainEntity.ErrUnavailable
	}
	referenceID, ownerType, ownerID, found, err := s.Lookup(ctx, actor, id)
	if err != nil {
		return projectDomainEntity.Source{}, err
	}
	if !found || (expectedOwnerID != "" && (ownerID != expectedOwnerID || ownerType != expectedKind)) {
		return projectDomainEntity.Source{}, projectcontract.ErrNotFound
	}
	return projectDomainEntity.Source{ID: referenceID, OwnerType: ownerType, OwnerID: ownerID}, nil
}
