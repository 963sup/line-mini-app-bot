package application

import (
	"context"
	"time"

	repositoryApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/repository/application/port"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

// Bindings owns the application lifecycle that links a LINE interaction group
// to a repository. The group remains an external binding, never an owner or an
// authorization grant.
type Bindings struct {
	Store repositoryApplicationPort.BindingStore
}

func (b *Bindings) ObservePersonal(ctx context.Context, owner, name, eventID string, at time.Time) error {
	if b == nil || b.Store == nil {
		return repositoryDomainEntity.ErrUnavailable
	}
	return b.Store.ObservePersonal(ctx, repositoryDomainEntity.PersonalObservation{OwnerID: owner, Name: name, EventID: eventID, At: at})
}

func (b *Bindings) ObserveGroup(ctx context.Context, group, status, eventID string, at time.Time, users []string) error {
	if b == nil || b.Store == nil {
		return repositoryDomainEntity.ErrUnavailable
	}
	return b.Store.ObserveGroup(ctx, repositoryDomainEntity.GroupObservation{GroupID: group, Status: status, EventID: eventID, At: at, Users: users})
}

func (b *Bindings) Repository(ctx context.Context, group string) (repositoryDomainEntity.Repository, error) {
	if b == nil || b.Store == nil {
		return repositoryDomainEntity.Repository{}, repositoryDomainEntity.ErrUnavailable
	}
	return b.Store.GetByGroupID(ctx, group)
}
