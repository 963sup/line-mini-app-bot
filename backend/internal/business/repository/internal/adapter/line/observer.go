package line

import (
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application"
)

import (
	"context"

	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type Observer struct {
	Bindings *repoapp.Bindings
}

// Observe uses the group facts parsed by the webhook dispatcher.
func (o *Observer) Observe(ctx context.Context, _ webhook.EventInterface, group *linetransport.GroupEvent) error {
	if o == nil || o.Bindings == nil || group == nil {
		return nil
	}
	status := group.Kind.ObservedAvailability()
	if status == "" {
		return nil
	}
	return o.Bindings.ObserveGroup(ctx, group.GroupID, status, group.EventID, group.At, group.Users)
}
