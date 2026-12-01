package application

import (
	"context"
	"errors"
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
	OwnerAccess       repositoryport.OwnerAccess
}

func (s *Service) UpdateAddress(ctx context.Context, actor, id string, expectedVersion int64, address repositoryentity.Address, now time.Time) (repositoryentity.Repository, error) {
	if !repositoryentity.ValidID(id) || actor == "" {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	if s.AddressWriter == nil {
		return repositoryentity.Repository{}, repositoryentity.ErrUnavailable
	}
	return s.AddressWriter.RunAddressChange(ctx, id, func(current repositoryentity.Repository, owner repositoryport.OrganizationOwner) (repositoryentity.Repository, error) {
		allowed, err := CanManage(actor, current, owner)
		if err != nil {
			return repositoryentity.Repository{}, err
		}
		if !allowed {
			return repositoryentity.Repository{}, repositoryentity.ErrNotFound
		}
		return current.ChangeAddress(expectedVersion, address, now)
	})
}

func (s *Service) Get(ctx context.Context, user, id string) (repositoryentity.Repository, error) {
	if !repositoryentity.ValidID(id) || user == "" {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	r, err := s.Store.GetByID(ctx, id)
	if err != nil {
		return repositoryentity.Repository{}, err
	}
	allowed, err := s.canRead(ctx, user, r)
	if err != nil {
		return repositoryentity.Repository{}, err
	}
	if !allowed {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	return r, nil
}

func (s *Service) List(ctx context.Context, user, cursor, ownerID string) (repositorydto.Page, error) {
	if user == "" || (ownerID != "" && !repositoryentity.ValidOwnerID(ownerID)) {
		return repositorydto.Page{}, repositoryentity.ErrNotFound
	}
	page, err := s.Store.Candidates(ctx, user, cursor, ownerID)
	if err != nil {
		return repositorydto.Page{}, err
	}
	items := make([]repositoryentity.Repository, 0, len(page.Items))
	for _, r := range page.Items {
		if ownerID != "" && r.OwnerID != ownerID {
			continue
		}
		allowed, err := s.canRead(ctx, user, r)
		if err != nil {
			return repositorydto.Page{}, err
		}
		if allowed {
			items = append(items, r)
		}
	}
	page.Items = items
	return page, nil
}

func (s *Service) canRead(ctx context.Context, user string, r repositoryentity.Repository) (bool, error) {
	return CanRead(user, r, func(id, actor string) (bool, error) {
		if s.OwnerAccess == nil {
			return false, repositoryentity.ErrUnavailable
		}
		return s.OwnerAccess.CanAccessOrganization(ctx, id, actor)
	})
}

func CanManage(actor string, r repositoryentity.Repository, owner repositoryport.OrganizationOwner) (bool, error) {
	return authorize(actor, r, authorizationapp.Manage, authorizationapp.OrganizationFacts{Owner: owner})
}

func CanRead(actor string, r repositoryentity.Repository, member repositoryport.CheckOrganization) (bool, error) {
	return authorize(actor, r, authorizationapp.Read, authorizationapp.OrganizationFacts{Member: member})
}

func CanContribute(actor string, r repositoryentity.Repository, member repositoryport.CheckOrganization) (bool, error) {
	return authorize(actor, r, authorizationapp.Contribute, authorizationapp.OrganizationFacts{Member: member})
}

func authorize(actor string, r repositoryentity.Repository, action authorizationapp.RepositoryAction, facts authorizationapp.OrganizationFacts) (bool, error) {
	if r.Status != "ACTIVE" || !repositoryentity.ValidTypedOwner(r.OwnerType, r.OwnerID) {
		return false, nil
	}
	scope := authorizationapp.OwnerScope{Type: authorizationapp.OwnerType(r.OwnerType), OwnerID: r.OwnerID}
	allowed, err := scope.Allows(actor, action, facts)
	if errors.Is(err, authorizationapp.ErrFactsUnavailable) {
		return false, repositoryentity.ErrUnavailable
	}
	return allowed, err
}

// ContentScope returns only the facts needed by repository-scoped content.
func (s *Service) ContentScope(ctx context.Context, actor, id string) (repositorydto.ContentScope, error) {
	r, err := s.Get(ctx, actor, id)
	if err != nil {
		return repositorydto.ContentScope{}, err
	}
	return repositorydto.ContentScope{ID: r.ID, OwnerID: r.OwnerID}, nil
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
