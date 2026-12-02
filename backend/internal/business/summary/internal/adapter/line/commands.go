package line

import (
	"context"
	"strings"
	"time"

	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

const SummaryCommand = "摘要"

func (b *Summary) Handler() linetransport.Handler {
	return linetransport.Handler{Owner: "summary", Commands: []string{SummaryCommand}, Handle: b.Reply, Failure: "summary temporarily unavailable"}
}

func (b *Summary) Reply(ctx context.Context, event webhook.EventInterface) (linetransport.Reply, bool, error) {
	if b == nil {
		return linetransport.Reply{}, false, nil
	}
	e, ok := event.(webhook.MessageEvent)
	if !ok || e.Mode != "active" {
		return linetransport.Reply{}, false, nil
	}
	g, ok := e.Source.(webhook.GroupSource)
	if !ok || g.GroupId == "" {
		return linetransport.Reply{}, false, nil
	}
	m, ok := e.Message.(webhook.TextMessageContent)
	if !ok {
		return linetransport.Reply{}, false, nil
	}
	command := strings.TrimSpace(m.Text)
	if command == SummaryCommand {
		if time.Since(time.UnixMilli(e.Timestamp)) > 24*time.Hour || time.UnixMilli(e.Timestamp).After(time.Now().Add(time.Minute)) {
			return linetransport.Reply{}, true, nil
		}
		if g.UserId == "" || e.WebhookEventId == "" || e.ReplyToken == "" {
			return linetransport.Reply{}, true, nil
		}
		j, err := b.Store.CreateOrGetJob(ctx, g.GroupId, e.WebhookEventId, command, e.Timestamp)
		if err != nil {
			return linetransport.Reply{}, true, err
		}
		if j.Kind != "summary" || j.Status != "pending" {
			return linetransport.Reply{}, true, nil
		}
		if err := b.Queue.Enqueue(ctx, j.Reference()); err != nil {
			return linetransport.Reply{}, true, err
		}
		text := "正在整理最近24小時的群聊（最多100則）。"
		return linetransport.Reply{Token: e.ReplyToken, Message: &messaging_api.TextMessage{Text: text}}, true, nil
	}
	return linetransport.Reply{}, false, nil
}
