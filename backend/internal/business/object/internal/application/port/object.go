package port

import (
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

import (
	"context"

	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/dto"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/event"
)

type Repositories interface {
	ContentScope(context.Context, string, string) (repository.ContentScope, error)
}

type Store interface {
	List(context.Context, repository.ContentScope, string, string, ...string) (objectdto.Page, error)
	Get(context.Context, repository.ContentScope, string, string) (objectentity.Object, error)
	Create(context.Context, repository.ContentScope, string, string, objectentity.Content) (objectentity.Object, error)
	Update(context.Context, repository.ContentScope, string, string, objectentity.Update) (objectentity.Object, error)
}

type QuantityHistory interface {
	ListQuantityChanges(context.Context, repository.ContentScope, string, string) (objectdto.QuantityChangePage, error)
}

// QuantityEvents reads and acknowledges committed revisions in the configured channel.
type QuantityEvents interface {
	PendingQuantityEvents(context.Context) ([]event.PendingRevision, error)
	ClaimQuantityEvent(context.Context, event.PendingRevision) (event.PendingRevision, bool, error)
	MarkQuantityEventAttempt(context.Context, string) error
	AcknowledgeQuantityEvent(context.Context, event.PendingRevision) error
}
