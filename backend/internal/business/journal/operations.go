package journal

import "context"

// Operations is implemented by the membership-aware persistent service.
// Actor is always supplied by the authenticated transport. Implementations
// authorize each read, redact inaccessible references and scope create retries
// by actor and key before returning data.
type Operations interface {
	Create(ctx context.Context, actor, key string, draft Draft) (Entry, error)
	Get(ctx context.Context, actor, id string) (Entry, error)
	List(ctx context.Context, actor string, filter Filter) (Page, error)
}

// GroupCatalog supplies the current product membership for both reads and listings.
type GroupCatalog interface {
	VisibleGroup(ctx context.Context, actor, group string) (bool, error)
	VisibleGroupIDs(ctx context.Context, actor, cursor string) (ids []string, next string, err error)
}
