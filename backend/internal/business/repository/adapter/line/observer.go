package line

import (
	repositoryApplication "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
)

import (
	"context"

	transport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type Observer struct {
	Bindings *repositoryApplication.Bindings
}

// Observe uses the group facts parsed by the webhook dispatcher.
func (o *Observer) Observe(ctx context.Context, _ webhook.EventInterface, group *transport.GroupEvent) error {
	if o == nil || o.Bindings == nil || group == nil {
		return nil
	}
	status := group.Kind.InteractionStatus()
	if status == "" {
		return nil
	}
	return o.Bindings.ObserveGroup(ctx, group.GroupID, status, group.EventID, group.At, group.Users)
}
