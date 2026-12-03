package query

import "context"

// ReferenceCatalog provides access checks for journal references.
type ReferenceCatalog struct {
	LookupRepository            func(ctx context.Context, actor, id string) (referenceID, ownerType, ownerID string, found bool, err error)
	LookupVisibleProjectOwnerID func(ctx context.Context, actor, ownerType, ownerID, id string) (string, error)
}
