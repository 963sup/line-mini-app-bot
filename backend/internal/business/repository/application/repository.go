package application

import (
	"context"
	"errors"
	"strings"
	"time"

	authorization "github.com/963sup/line-mini-app-bot/internal/business/authorization/application"
	repositoryApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/repository/application/port"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type Service struct {
	Governance        repositoryApplicationPort.Governance
	VerifyGroupMember func(context.Context, string, string) (bool, error)
	Store             repositoryApplicationPort.Store
	AddressWriter     repositoryApplicationPort.AddressWriter
	OwnerAccess       repositoryApplicationPort.OwnerAccess
}

func (s *Service) UpdateAddress(ctx context.Context, actor, id string, expectedVersion int64, address repositoryDomainEntity.Address, now time.Time) (repositoryDomainEntity.Repository, error) {
	if !repositoryDomainEntity.ValidID(id) || actor == "" {
		return repositoryDomainEntity.Repository{}, repositoryDomainEntity.ErrNotFound
	}
	if s.AddressWriter == nil {
		return repositoryDomainEntity.Repository{}, repositoryDomainEntity.ErrUnavailable
	}
	return s.AddressWriter.RunAddressChange(ctx, id, func(current repositoryDomainEntity.Repository, owner repositoryApplicationPort.OrganizationOwner) (repositoryDomainEntity.Repository, error) {
		allowed, err := CanManage(actor, current, owner)
		if err != nil {
			return repositoryDomainEntity.Repository{}, err
		}
		if !allowed {
			return repositoryDomainEntity.Repository{}, repositoryDomainEntity.ErrNotFound
		}
		return current.ChangeAddress(expectedVersion, address, now)
	})
}

func (s *Service) Get(ctx context.Context, user, id string) (repositoryDomainEntity.Repository, error) {
	if !repositoryDomainEntity.ValidID(id) || user == "" {
		return repositoryDomainEntity.Repository{}, repositoryDomainEntity.ErrNotFound
	}
	r, err := s.Store.GetByID(ctx, id)
	if err != nil {
		return repositoryDomainEntity.Repository{}, err
	}
	allowed, err := s.allowed(ctx, user, r)
	if err != nil {
		return repositoryDomainEntity.Repository{}, err
	}
	if !allowed {
		return repositoryDomainEntity.Repository{}, repositoryDomainEntity.ErrNotFound
	}
	return r, nil
}

func (s *Service) List(ctx context.Context, user, cursor, ownerID string) (repositoryApplicationDto.Page, error) {
	if user == "" || (ownerID != "" && !repositoryDomainEntity.ValidOwnerID(ownerID)) {
		return repositoryApplicationDto.Page{}, repositoryDomainEntity.ErrNotFound
	}
	page, err := s.Store.Candidates(ctx, user, cursor, ownerID)
	if err != nil {
		return repositoryApplicationDto.Page{}, err
	}
	items := make([]repositoryDomainEntity.Repository, 0, len(page.Items))
	for _, r := range page.Items {
		if ownerID != "" && r.OwnerID != ownerID {
			continue
		}
		allowed, err := s.allowed(ctx, user, r)
		if err != nil {
			return repositoryApplicationDto.Page{}, err
		}
		if allowed {
			items = append(items, r)
		}
	}
	page.Items = items
	return page, nil
}

func (s *Service) allowed(ctx context.Context, user string, r repositoryDomainEntity.Repository) (bool, error) {
	return CanRead(user, r, func(id, actor string) (bool, error) {
		if s.OwnerAccess == nil {
			return false, repositoryDomainEntity.ErrUnavailable
		}
		return s.OwnerAccess.CanAccessOrganization(ctx, id, actor)
	})
}

func CanManage(actor string, r repositoryDomainEntity.Repository, owner repositoryApplicationPort.OrganizationOwner) (bool, error) {
	return authorize(actor, r, authorization.Manage, authorization.OrganizationFacts{Owner: owner})
}

func CanRead(actor string, r repositoryDomainEntity.Repository, member repositoryApplicationPort.CheckOrganization) (bool, error) {
	return authorize(actor, r, authorization.Read, authorization.OrganizationFacts{Member: member})
}

func CanContribute(actor string, r repositoryDomainEntity.Repository, member repositoryApplicationPort.CheckOrganization) (bool, error) {
	return authorize(actor, r, authorization.Contribute, authorization.OrganizationFacts{Member: member})
}

func authorize(actor string, r repositoryDomainEntity.Repository, action authorization.RepositoryAction, facts authorization.OrganizationFacts) (bool, error) {
	if r.Status != "ACTIVE" || !repositoryDomainEntity.ValidTypedOwner(r.OwnerType, r.OwnerID) {
		return false, nil
	}
	scope := authorization.OwnerScope{Type: authorization.OwnerType(r.OwnerType), OwnerID: r.OwnerID}
	allowed, err := scope.Allows(actor, action, facts)
	if errors.Is(err, authorization.ErrFactsUnavailable) {
		return false, repositoryDomainEntity.ErrUnavailable
	}
	return allowed, err
}

// ContentScope returns only the facts needed by repository-scoped content.
func (s *Service) ContentScope(ctx context.Context, actor, id string) (repositoryApplicationDto.ContentScope, error) {
	r, err := s.Get(ctx, actor, id)
	if err != nil {
		return repositoryApplicationDto.ContentScope{}, err
	}
	return repositoryApplicationDto.ContentScope{ID: r.ID, OwnerID: r.OwnerID}, nil
}

// OwnerID returns the owner visible to the actor through the normal read path.
func (s *Service) OwnerID(ctx context.Context, actor, id string) (string, string, error) {
	item, err := s.Get(ctx, actor, id)
	if err != nil {
		return "", "", err
	}
	return strings.ToLower(string(item.OwnerType)), item.OwnerID, nil
}

func (s *Service) ChangeLineBinding(ctx context.Context, actor, id, group, request string, linked bool) error {
	return authorization.CompleteBinding(ctx, group, s.VerifyGroupMember, func(signer string) error {
		return s.Governance.ChangeLineBinding(ctx, actor, id, group, request, linked, signer)
	}, repositoryDomainEntity.ErrNotFound, repositoryDomainEntity.ErrUnavailable)
}
