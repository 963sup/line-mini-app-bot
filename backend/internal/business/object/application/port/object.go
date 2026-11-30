package port

import (
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
)

import (
	"context"

	objectApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/event"
)

type Repositories interface {
	ContentScope(context.Context, string, string) (repositorydto.ContentScope, error)
}

type Store interface {
	List(context.Context, repositorydto.ContentScope, string, string, ...string) (objectApplicationDto.Page, error)
	Get(context.Context, repositorydto.ContentScope, string) (objectDomainEntity.Object, error)
	Create(context.Context, repositorydto.ContentScope, string, string, objectDomainEntity.Content) (objectDomainEntity.Object, error)
	Update(context.Context, repositorydto.ContentScope, string, string, objectDomainEntity.Update) (objectDomainEntity.Object, error)
}

type QuantityHistory interface {
	ListQuantityChanges(context.Context, repositorydto.ContentScope, string, string) (objectApplicationDto.QuantityChangePage, error)
}

// QuantityEvents reads and acknowledges committed revisions in the configured channel.
type QuantityEvents interface {
	PendingQuantityEvents(context.Context) ([]event.PendingRevision, error)
	MarkQuantityEventAttempt(context.Context, string) error
	AcknowledgeQuantityEvent(context.Context, string) error
}
