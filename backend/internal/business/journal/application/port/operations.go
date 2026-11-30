package port

import (
	"context"

	journaldto "github.com/963sup/line-mini-app-bot/internal/business/journal/application/dto"
	journalentity "github.com/963sup/line-mini-app-bot/internal/business/journal/domain/entity"
)

// Operations is implemented by the membership-aware persistent service.
// Actor is always supplied by the authenticated transport. Implementations
// authorize each read, redact inaccessible references and scope create retries
// by actor and key before returning data.
type Operations interface {
	Create(ctx context.Context, actor, key string, draft journalentity.Draft) (journalentity.Entry, error)
	Get(ctx context.Context, actor, id string) (journalentity.Entry, error)
	List(ctx context.Context, actor string, filter journaldto.Filter) (journaldto.Page, error)
}
