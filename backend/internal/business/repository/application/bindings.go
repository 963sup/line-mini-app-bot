package application

import (
	"context"
	"time"

	repositoryport "github.com/963sup/line-mini-app-bot/internal/business/repository/application/port"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

// Bindings owns the application lifecycle that links a LINE interaction group
// to a repository. The group remains an external binding, never an owner or an
// authorization grant.
type Bindings struct {
	Store repositoryport.BindingStore
}

func (b *Bindings) ObserveGroup(ctx context.Context, group, status, eventID string, at time.Time, users []string) error {
	if b == nil || b.Store == nil {
		return repositoryentity.ErrUnavailable
	}
	return b.Store.ObserveGroup(ctx, repositoryentity.GroupObservation{GroupID: group, Status: status, EventID: eventID, At: at, Users: users})
}

func (b *Bindings) Repository(ctx context.Context, group string) (repositoryentity.Repository, error) {
	if b == nil || b.Store == nil {
		return repositoryentity.Repository{}, repositoryentity.ErrUnavailable
	}
	return b.Store.GetByGroupID(ctx, group)
}
