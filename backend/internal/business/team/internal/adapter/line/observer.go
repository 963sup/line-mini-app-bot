package line

import (
	"context"
	"errors"

	teamentity "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/entity"
	teamevent "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/event"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type Observer struct {
	Store interface {
		Observe(context.Context, teamevent.Observation) error
		GetByID(context.Context, string) (teamentity.Group, error)
	}
	GroupName func(context.Context, string) string
}

// Observe uses the group facts parsed by the webhook dispatcher.
func (o *Observer) Observe(ctx context.Context, _ webhook.EventInterface, group *linetransport.GroupEvent) error {
	if o == nil || o.Store == nil {
		return nil
	}
	if group == nil {
		return nil
	}
	status := group.Kind.ObservedAvailability()
	if status == "" {
		return nil
	}
	name := ""
	if status == "ACTIVE" && o.GroupName != nil {
		lookupName := group.Kind == linetransport.GroupBotJoined
		if !lookupName {
			current, err := o.Store.GetByID(ctx, group.GroupID)
			if err != nil && !errors.Is(err, teamentity.ErrNotFound) {
				return err
			}
			lookupName = errors.Is(err, teamentity.ErrNotFound) || current.Name == ""
		}
		if lookupName {
			name = group.ResolveName(ctx, o.GroupName)
		}
	}
	err := o.Store.Observe(ctx, teamevent.Observation{GroupID: group.GroupID, Name: name, Status: status, EventID: group.EventID, At: group.At, Users: group.Users})
	return err
}
