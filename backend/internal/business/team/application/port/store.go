package port

import (
	"context"
	"errors"

	teamdto "github.com/963sup/line-mini-app-bot/internal/business/team/application/dto"
	teamentity "github.com/963sup/line-mini-app-bot/internal/business/team/domain/entity"
	teamevent "github.com/963sup/line-mini-app-bot/internal/business/team/domain/event"
)

var (
	ErrUnavailable = errors.New("group unavailable")
	ErrCursor      = errors.New("invalid group cursor")
)

type Store interface {
	Observe(context.Context, teamevent.Observation) error
	GetByID(context.Context, string) (teamentity.Group, error)
	Candidates(context.Context, string, string) (teamdto.Page, error)
}

type Membership interface {
	IsMember(context.Context, string, string) (bool, error)
}
