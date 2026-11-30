package query

import (
	"context"

	groupdto "github.com/963sup/line-mini-app-bot/internal/business/team/application/dto"
	groupentity "github.com/963sup/line-mini-app-bot/internal/business/team/domain/entity"
)

// GroupCatalog supplies the current product membership for both reads and listings.
type GroupCatalog interface {
	Get(context.Context, string, string) (groupentity.Group, error)
	List(context.Context, string, string) (groupdto.Page, error)
}

// ReferenceCatalog provides access checks for journal references.
type ReferenceCatalog struct {
	Groups          GroupCatalog
	RepositoryOwner func(ctx context.Context, actor, id string) (string, string, error)
	ProjectOwner    func(ctx context.Context, actor, ownerType, group, id string) (string, error)
}
