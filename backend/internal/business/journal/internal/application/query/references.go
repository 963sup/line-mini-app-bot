package query

import (
	"context"

	"github.com/963sup/line-mini-app-bot/internal/business/journal"
)

// ReferenceCatalog provides access checks for journal references.
type ReferenceCatalog struct {
	Groups                      journal.GroupCatalog
	LookupRepository            func(ctx context.Context, actor, id string) (referenceID, ownerType, ownerID string, found bool, err error)
	LookupVisibleProjectOwnerID func(ctx context.Context, actor, ownerType, group, id string) (string, error)
}
