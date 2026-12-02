package application

import (
	"context"

	"strings"
	"time"

	authorizationapp "github.com/963sup/line-mini-app-bot/internal/business/authorization/application"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryport "github.com/963sup/line-mini-app-bot/internal/business/repository/application/port"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type Service struct {
	Governance        repositoryport.Governance
	VerifyGroupMember func(context.Context, string, string) (bool, error)
	Store             repositoryport.Store
	AddressWriter     repositoryport.AddressWriter
}

func (s *Service) UpdateAddress(ctx context.Context, actor, id string, expectedVersion int64, address repositoryentity.Address, now time.Time) (repositoryentity.Repository, error) {
	if !repositoryentity.ValidID(id) || actor == "" {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	if s.AddressWriter == nil {
		return repositoryentity.Repository{}, repositoryentity.ErrUnavailable
	}
	return s.AddressWriter.RunAddressChange(ctx, actor, id, func(current repositoryentity.Repository) (repositoryentity.Repository, error) {
		return current.ChangeAddress(expectedVersion, address, now)
	})
}

func (s *Service) Get(ctx context.Context, user, id string) (repositoryentity.Repository, error) {
	if !repositoryentity.ValidID(id) || user == "" {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	return s.Store.GetVisible(ctx, user, id)
}

func (s *Service) List(ctx context.Context, user, cursor, ownerID string) (repositorydto.Page, error) {
	if user == "" || (ownerID != "" && !repositoryentity.ValidOwnerID(ownerID)) {
		return repositorydto.Page{}, repositoryentity.ErrNotFound
	}
	return s.Store.ListVisible(ctx, user, cursor, ownerID)
}

// ContentScope returns only the facts needed by repository-scoped content.
func (s *Service) ContentScope(ctx context.Context, actor, id string) (repositorydto.ContentScope, error) {
	r, err := s.Get(ctx, actor, id)
	if err != nil {
		return repositorydto.ContentScope{}, err
	}
	return repositorydto.ContentScope{ID: r.ID, OwnerID: r.OwnerID, ViewerRole: r.ViewerRole}, nil
}

// LookupVisibleOwner returns the owner type and ID through the actor-scoped read path.
func (s *Service) LookupVisibleOwner(ctx context.Context, actor, id string) (string, string, error) {
	item, err := s.Get(ctx, actor, id)
	if err != nil {
		return "", "", err
	}
	return strings.ToLower(string(item.OwnerType)), item.OwnerID, nil
}

func (s *Service) ChangeLineBinding(ctx context.Context, actor, id, group, request string, linked bool) error {
	return authorizationapp.CompleteBinding(ctx, group, s.VerifyGroupMember, func(signer string) error {
		return s.Governance.ChangeLineBinding(ctx, actor, id, group, request, linked, signer)
	}, repositoryentity.ErrNotFound, repositoryentity.ErrUnavailable)
}
