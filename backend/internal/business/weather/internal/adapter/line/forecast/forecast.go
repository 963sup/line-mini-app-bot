package line

import (
	weatherDomainEntityForecast "github.com/963sup/line-mini-app-bot/internal/business/weather/internal/domain/entity/forecast"
)

import (
	"context"
	"errors"

	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type ForecastLookup interface {
	Lookup(context.Context, float64, float64, string) (weatherDomainEntityForecast.Forecast, error)
}

func Handler(client ForecastLookup) linetransport.Handler {
	return linetransport.Handler{Handle: func(ctx context.Context, event webhook.EventInterface) (linetransport.Reply, bool, error) {
		reply, handled := ReplyForEvent(ctx, event, client)
		return reply, handled, nil
	}}
}

func ReplyForEvent(ctx context.Context, event webhook.EventInterface, client ForecastLookup) (linetransport.Reply, bool) {
	e, ok := event.(webhook.MessageEvent)
	if !ok || !linetransport.CanReply(e.Mode, e.ReplyToken, e.DeliveryContext) {
		return linetransport.Reply{}, false
	}
	g, ok := e.Source.(webhook.GroupSource)
	if !ok || g.GroupId == "" {
		return linetransport.Reply{}, false
	}
	m, ok := e.Message.(webhook.LocationMessageContent)
	if !ok {
		return linetransport.Reply{}, false
	}
	reply := linetransport.Reply{Token: e.ReplyToken}
	if client == nil {
		reply.Message = &messaging_api.TextMessage{Text: "天氣查詢尚未設定。"}
		return reply, true
	}
	f, err := client.Lookup(ctx, m.Latitude, m.Longitude, m.Address)
	if err != nil {
		text := "暫時無法取得天氣，請稍後再分享位置。"
		if errors.Is(err, weatherDomainEntityForecast.ErrOutsideCoverage) {
			text = "此位置不在目前支援的臺灣區域預報範圍內。"
		}
		reply.Message = &messaging_api.TextMessage{Text: text}
	} else {
		reply.Message = Weather(f)
	}
	return reply, true
}
