package line

import (
	"context"
	"net/url"
	"strings"

	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

// Handler opens the existing template library; authorization stays in the Mini App.
func Handler(appURL string) linetransport.Handler {
	return linetransport.Handler{Owner: "object", Commands: []string{"物件範本"}, Handle: func(_ context.Context, e webhook.EventInterface) (linetransport.Reply, bool, error) {
		msg, ok := e.(webhook.MessageEvent)
		if !ok || !linetransport.CanReply(msg.Mode, msg.ReplyToken, msg.DeliveryContext) {
			return linetransport.Reply{}, false, nil
		}
		t, ok := msg.Message.(webhook.TextMessageContent)
		if !ok || strings.TrimSpace(t.Text) != "物件範本" {
			return linetransport.Reply{}, false, nil
		}
		target, err := url.JoinPath(appURL, "object-templates")
		if err != nil || appURL == "" {
			return linetransport.Reply{}, false, nil
		}
		return linetransport.Reply{Token: msg.ReplyToken, Message: &messaging_api.TemplateMessage{AltText: "開啟物件範本", Template: &messaging_api.ButtonsTemplate{Text: "在 MINI App 查詢、建立或編輯物件範本。", Actions: []messaging_api.ActionInterface{&messaging_api.UriAction{Label: "開啟物件範本", Uri: target}}}}}, true, nil
	}}
}
