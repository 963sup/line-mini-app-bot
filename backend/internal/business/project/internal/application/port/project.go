package port

import (
	"context"

	projectApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/dto"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

type Sources interface {
	Authorize(context.Context, string, string, string, string) (projectDomainEntity.Source, error)
}

type Store interface {
	List(context.Context, Scope, string, string) (projectApplicationDto.Page, error)
	Get(context.Context, Scope, string) (projectDomainEntity.Project, error)
	Create(context.Context, Scope, string, string, projectDomainEntity.Content) (projectDomainEntity.Project, error)
	RunUpdate(ctx context.Context, scope Scope, id string, update func(UpdateWork) error) (projectDomainEntity.Project, error)

	CheckDefaultSource(context.Context, Scope, *projectDomainEntity.Project) error
	Inspections(context.Context, Scope, string, string, string) ([]projectDomainEntity.InspectionSubmission, error)
	ListItems(context.Context, Scope, string, string, string) (projectApplicationDto.ItemPage, error)
	ItemPresent(context.Context, Scope, string, string, projectDomainEntity.Item) (bool, error)
	ChangeItem(context.Context, Scope, string, string, projectDomainEntity.Item, bool, int64) (projectDomainEntity.Project, error)
}

type UpdateWork interface {
	Current() (projectDomainEntity.Project, error)
	ReadItem(id string) (projectDomainEntity.Item, error)
	RepositoryLinked(id string) (bool, error)
	CheckLinkSource(id string) error
	Save(actor string, previous, updated projectDomainEntity.Project, changes UpdateWrites) error
}

type UpdateWrites struct {
	ItemArchived       bool
	ItemID, ItemStatus string
	RepositoryID       string
	LinkRepository     bool
}

type Scope struct {
	OwnerType, OwnerID, DefaultRepositoryID, Actor string

	Sources        Sources
	SelectedSource projectDomainEntity.Source
}

// ReferenceSource resolves a reference against the default or explicitly authorized source.
func (r Scope) ReferenceSource(repositoryID string) (projectDomainEntity.Source, error) {
	if repositoryID == r.DefaultRepositoryID {
		return projectDomainEntity.Source{ID: repositoryID, OwnerType: r.OwnerType, OwnerID: r.OwnerID}, nil
	}
	if repositoryID != r.SelectedSource.ID {
		return projectDomainEntity.Source{}, projectDomainEntity.ErrForbidden
	}
	return r.SelectedSource, nil
}
