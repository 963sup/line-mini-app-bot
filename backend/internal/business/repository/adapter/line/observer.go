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
	Bindings  *repositoryApplication.Bindings
	GroupName func(context.Context, string) string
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
	if !lineid.ValidUser(group.ActorID) && group.Kind != transport.GroupBotLeft {
		return nil
	}
	status := group.Kind.InteractionStatus()
	if status == "" {
		return nil
	}
	actor := group.ActorID
	if status == "INACTIVE" {
		actor = ""
	}
	name := ""
	if status == "ACTIVE" && o.GroupName != nil {
		lookupName := group.Kind == transport.GroupBotJoined
		if !lookupName {
			var err error
			lookupName, err = o.Bindings.NeedsName(ctx, group.GroupID)
			if err != nil {
				return err
			}
		}
		if lookupName {
			name = group.ResolveName(ctx, o.GroupName)
		}
	}
	return o.Bindings.ObserveGroup(ctx, actor, group.GroupID, name, status, group.EventID, group.At, group.Users)
}
