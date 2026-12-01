package line

import (
	"context"

	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"

	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

// resolveEventAccountIDs adapts signed provider identities before dispatch to business handlers.
// The decoded request, group identifiers, message identifiers and reply tokens remain intact.
func resolveEventAccountIDs(ctx context.Context, event webhook.EventInterface, resolve func(context.Context, string) (string, error)) (webhook.EventInterface, error) {
	lookup := func(id string) (string, error) {
		if id == "" {
			return "", nil
		}
		if resolve == nil {
			return "", authentication.ErrUnavailable
		}
		return resolve(ctx, id)
	}
	source := func(s webhook.SourceInterface) (webhook.SourceInterface, error) {
		var err error
		switch v := s.(type) {
		case webhook.UserSource:
			v.UserId, err = lookup(v.UserId)
			return v, err
		case webhook.GroupSource:
			v.UserId, err = lookup(v.UserId)
			return v, err
		case webhook.RoomSource:
			v.UserId, err = lookup(v.UserId)
			return v, err
		}
		return s, nil
	}
	var err error
	switch e := event.(type) {
	case webhook.MessageEvent:
		e.Source, err = source(e.Source)
		return e, err
	case webhook.PostbackEvent:
		e.Source, err = source(e.Source)
		return e, err
	case webhook.JoinEvent:
		e.Source, err = source(e.Source)
		return e, err
	case webhook.LeaveEvent:
		e.Source, err = source(e.Source)
		return e, err
	case webhook.MemberJoinedEvent:
		e.Source, err = source(e.Source)
		if err != nil {
			return nil, err
		}
		if e.Joined != nil {
			members := make([]webhook.UserSource, 0, len(e.Joined.Members))
			for _, m := range e.Joined.Members {
				m.UserId, err = lookup(m.UserId)
				if err != nil {
					return nil, err
				}
				members = append(members, m)
			}
			e.Joined = &webhook.JoinedMembers{Members: members}
		}
		return e, nil
	}
	return event, nil
}
