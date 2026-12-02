package port

import (
	"context"

	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

type Store interface {
	GetVisible(context.Context, string, string) (repositoryentity.Repository, error)
	ListVisible(context.Context, string, string, string) (repositorydto.Page, error)
}

type BindingStore interface {
	ObserveGroup(context.Context, repositoryentity.GroupObservation) error
	GetByGroupID(context.Context, string) (repositoryentity.Repository, error)
}

type AddressChange func(repositoryentity.Repository) (repositoryentity.Repository, error)

type AddressWriter interface {
	RunAddressChange(context.Context, string, string, AddressChange) (repositoryentity.Repository, error)
}

type Governance interface {
	GroupRepository(context.Context, string, string) (string, error)
	GetLineBinding(context.Context, string, string) (*string, error)
	CreateRepository(context.Context, string, string, string, repositoryentity.OwnerType, string) error
	ChangeLineBinding(context.Context, string, string, string, string, bool, string) error
}

type Collaborations interface {
	ListCollaborations(context.Context, string, string, string) (repositoryentity.CollaborationPage, error)
	ChangeCollaboration(context.Context, string, string, repositoryentity.CollaborationChange) error
}
