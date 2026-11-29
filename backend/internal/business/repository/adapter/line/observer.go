package line

import (
	repositoryApplication "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
)

import (
	"context"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"

	transport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type Observer struct {
	Bindings *repositoryApplication.Bindings
}

// Observe uses the group facts parsed by the webhook dispatcher.
func (o *Observer) Observe(ctx context.Context, event webhook.EventInterface, group *transport.GroupEvent) error {
	if o == nil || o.Bindings == nil {
		return nil
	}
	if follow, ok := event.(webhook.FollowEvent); ok && follow.Mode == "active" && follow.Timestamp > 0 && follow.WebhookEventId != "" {
		if person, ok := follow.Source.(webhook.UserSource); ok && lineid.ValidUser(person.UserId) {
			return o.Bindings.ObservePersonal(ctx, person.UserId, "個人儲存庫", follow.WebhookEventId, time.UnixMilli(follow.Timestamp))
		}
	}
	if group == nil {
		return nil
	}
	status := group.Kind.InteractionStatus()
	if status == "" {
		return nil
	}
	return o.Bindings.ObserveGroup(ctx, group.GroupID, status, group.EventID, group.At, group.Users)
}
