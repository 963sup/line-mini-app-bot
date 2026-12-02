package line

import (
	"context"
	"net/url"
	"strings"

	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

func EngineeringHandler(appURL string, catalog *repoapp.Service) linetransport.Handler {
	return linetransport.Handler{Owner: "repository", Commands: []string{"我的工程"}, Failure: "repository temporarily unavailable", Handle: func(ctx context.Context, event webhook.EventInterface) (linetransport.Reply, bool, error) {
		return MyEngineering(ctx, event, appURL, catalog)
	}}
}

func MyEngineering(ctx context.Context, event webhook.EventInterface, appURL string, catalog *repoapp.Service) (linetransport.Reply, bool, error) {
	msg, ok := event.(webhook.MessageEvent)
	if !ok || !linetransport.CanReply(msg.Mode, msg.ReplyToken, msg.DeliveryContext) {
		return linetransport.Reply{}, false, nil
	}
	user, private := msg.Source.(webhook.UserSource)
	text, isText := msg.Message.(webhook.TextMessageContent)
	if !private || user.UserId == "" || !isText || strings.TrimSpace(text.Text) != "我的工程" {
		return linetransport.Reply{}, false, nil
	}
	if catalog == nil {
		return linetransport.Reply{}, true, repositoryentity.ErrUnavailable
	}
	page, err := catalog.List(ctx, user.UserId, "", "")
	if err != nil {
		return linetransport.Reply{}, true, err
	}
	columns := []messaging_api.CarouselColumn{}
	for _, repo := range page.Items[:min(len(page.Items), 5)] {
		name := repo.Name
		if name == "" {
			name = "工程儲存庫"
		}
		if link := repositoryURL(appURL, true, repo.ID); link != "" {
			columns = append(columns, messaging_api.CarouselColumn{Title: "我的工程", Text: name, Actions: []messaging_api.ActionInterface{&messaging_api.UriAction{Label: "開啟工程", Uri: link}}})
		}
	}
	if len(page.Items) == 0 && page.NextCursor == "" {
		return linetransport.Reply{Token: msg.ReplyToken, Message: &messaging_api.TextMessage{Text: "目前沒有可開啟的工程。"}}, true, nil
	}
	if len(page.Items) > 5 || page.NextCursor != "" {
		if link := repositoryURL(appURL, false); link != "" {
			columns = append(columns, messaging_api.CarouselColumn{Title: "我的工程", Text: "還有更多可開啟的工程", Actions: []messaging_api.ActionInterface{&messaging_api.UriAction{Label: "查看完整清單", Uri: link}}})
		}
	}
	if len(columns) == 0 {
		return linetransport.Reply{Token: msg.ReplyToken, Message: &messaging_api.TextMessage{Text: "工程入口目前無法使用。"}}, true, nil
	}
	return linetransport.Reply{Token: msg.ReplyToken, Message: &messaging_api.TemplateMessage{AltText: "選擇我的工程", Template: &messaging_api.CarouselTemplate{Columns: columns}}}, true, nil
}

func repositoryURL(appURL string, group bool, ids ...string) string {
	if group && (len(ids) != 1 || !repositoryentity.ValidID(ids[0])) {
		return ""
	}
	if appURL == "" {
		return ""
	}
	u, err := url.Parse(appURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	q := u.Query()
	q.Set("repositories", "1")
	if group {
		q.Set("repository", ids[0])
	}
	u.RawQuery = q.Encode()
	return u.String()
}
