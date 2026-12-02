package port

import (
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
)

import (
	"context"

	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/event"
)

type Repositories interface {
	ContentScope(context.Context, string, string) (repositorydto.ContentScope, error)
}

type Store interface {
	List(context.Context, repositorydto.ContentScope, string, string, ...string) (objectdto.Page, error)
	Get(context.Context, repositorydto.ContentScope, string, string) (objectentity.Object, error)
	Create(context.Context, repositorydto.ContentScope, string, string, objectentity.Content) (objectentity.Object, error)
	Update(context.Context, repositorydto.ContentScope, string, string, objectentity.Update) (objectentity.Object, error)
}

type QuantityHistory interface {
	ListQuantityChanges(context.Context, repositorydto.ContentScope, string, string) (objectdto.QuantityChangePage, error)
}

// QuantityEvents reads and acknowledges committed revisions in the configured channel.
type QuantityEvents interface {
	PendingQuantityEvents(context.Context) ([]event.PendingRevision, error)
	MarkQuantityEventAttempt(context.Context, string) error
	AcknowledgeQuantityEvent(context.Context, event.PendingRevision) error
}
