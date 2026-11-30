package query

import (
	"context"

	teamdto "github.com/963sup/line-mini-app-bot/internal/business/team/application/dto"
	teamentity "github.com/963sup/line-mini-app-bot/internal/business/team/domain/entity"
)

// GroupCatalog supplies the current product membership for both reads and listings.
type GroupCatalog interface {
	Get(context.Context, string, string) (teamentity.Group, error)
	List(context.Context, string, string) (teamdto.Page, error)
}

// ReferenceCatalog provides access checks for journal references.
type ReferenceCatalog struct {
	Groups                       GroupCatalog
	LookupVisibleRepositoryOwner func(ctx context.Context, actor, id string) (string, string, error)
	LookupVisibleProjectOwnerID  func(ctx context.Context, actor, ownerType, group, id string) (string, error)
}
