package application

import (
	"context"
	"errors"
	"time"

	repositoryport "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/port"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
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

// LinkedRepositoryID returns an empty ID for a group without a repository link.
// The link identifies a destination and does not authorize access.
func (b *Bindings) LinkedRepositoryID(ctx context.Context, group string) (string, error) {
	if b == nil || b.Store == nil {
		return "", repositoryentity.ErrUnavailable
	}
	repo, err := b.Store.GetByGroupID(ctx, group)
	if errors.Is(err, repositoryentity.ErrNotFound) {
		return "", nil
	}
	return repo.ID, err
}
