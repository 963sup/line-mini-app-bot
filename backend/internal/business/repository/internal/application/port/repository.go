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
	DeleteRepository(context.Context, string, string, string, int64) error
	RestoreRepository(context.Context, string, string, string, int64) (repositoryentity.Repository, error)
	ListDeletedRepositories(context.Context, string, repositoryentity.OwnerType, string, string) (repositorydto.Page, error)
	SetArchive(context.Context, string, string, repositoryentity.ArchiveChange) (repositoryentity.Repository, error)
	VisibilitySettings(context.Context, string, string) (repositoryentity.VisibilitySettings, error)
	ChangeVisibility(context.Context, string, string, repositoryentity.Visibility, int64, int64) (repositoryentity.VisibilitySettings, error)
	TeamGrantOptions(context.Context, string, string) ([]repositorydto.TeamGrantOption, error)
	TeamRepositories(context.Context, string, string, string) (repositorydto.TeamRepositoriesPage, error)
	ChangeTeamGrant(context.Context, repositoryentity.TeamGrantChange) error
	GetOverview(context.Context, string, string) (repositoryentity.Repository, error)
	GroupRepository(context.Context, string, string) (string, error)
	GetLineBinding(context.Context, string, string) (*string, error)
	CreateRepository(ctx context.Context, actor, id, name string, kind repositoryentity.OwnerType, owner, slug string) error
	RenameRepository(ctx context.Context, actor string, id string, name string, slug string, version int64) (repositoryentity.Repository, error)
	ResolveRepository(ctx context.Context, actor string, kind repositoryentity.OwnerType, owner, slug string) (repositoryentity.Repository, error)
	ResolveResourceLocation(ctx context.Context, actor string, ownerType repositoryentity.OwnerType, owner, slug, kind string, number int64) (repositorydto.ResourceLocation, error)
	ChangeLineBinding(context.Context, string, string, string, string, bool, string) error
}

type Collaborations interface {
	ListOutsideCollaborators(ctx context.Context, organizationID, repositoryID, actor, cursor string) (repositoryentity.CollaborationPage, error)
	ListCollaborations(context.Context, string, string, string) (repositoryentity.CollaborationPage, error)
	ChangeCollaboration(context.Context, string, string, repositoryentity.CollaborationChange) error
}
