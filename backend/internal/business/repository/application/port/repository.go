package port

import (
	"context"

	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type Store interface {
	GetByID(context.Context, string) (repositoryentity.Repository, error)
	Candidates(context.Context, string, string, string) (repositorydto.Page, error)
}

type BindingStore interface {
	ObserveGroup(context.Context, repositoryentity.GroupObservation) error
	GetByGroupID(context.Context, string) (repositoryentity.Repository, error)
}

// CheckOrganization reads membership from the same snapshot as the repository.
type (
	CheckOrganization func(organizationID, actor string) (bool, error)
	OrganizationOwner func(organizationID string) (string, error)
	AddressChange     func(repositoryentity.Repository, OrganizationOwner) (repositoryentity.Repository, error)
)

type AddressWriter interface {
	RunAddressChange(context.Context, string, AddressChange) (repositoryentity.Repository, error)
}

type OwnerAccess interface {
	CanAccessOrganization(context.Context, string, string) (bool, error)
}

type Governance interface {
	GroupRepository(context.Context, string, string) (string, error)
	GetLineBinding(context.Context, string, string) (*string, error)
	CreateRepository(context.Context, string, string, string, repositoryentity.OwnerType, string) error
	ChangeLineBinding(context.Context, string, string, string, string, bool, string) error
}
