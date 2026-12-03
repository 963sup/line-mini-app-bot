package line

import (
	"github.com/963sup/line-mini-app-bot/internal/business/weather/internal/application"
	weatherDomainEntityForecast "github.com/963sup/line-mini-app-bot/internal/business/weather/internal/domain/entity/forecast"
)

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type weatherStub struct {
	calls    int
	lat, lon float64
	err      error
}

func (s *weatherStub) Lookup(_ context.Context, lat, lon float64, _ string) (weatherDomainEntityForecast.Forecast, error) {
	s.calls++
	s.lat, s.lon = lat, lon
	return weatherDomainEntityForecast.Forecast{Region: "臺北市", Description: "多雲", Start: time.Now(), End: time.Now().Add(time.Hour)}, s.err
}

func TestWeatherOnlyGroupLocation(t *testing.T) {
	for _, tc := range []struct {
		name       string
		source     webhook.SourceInterface
		message    webhook.MessageContentInterface
		redelivery bool
		want       bool
	}{
		{"LINE map", webhook.GroupSource{GroupId: "group"}, webhook.LocationMessageContent{Latitude: 25, Longitude: 121}, false, true},
		{"map URL", webhook.GroupSource{GroupId: "group"}, webhook.TextMessageContent{Text: "https://maps.google.com"}, false, false},
		{"direct location", webhook.UserSource{UserId: "user"}, webhook.LocationMessageContent{}, false, false},
		{"redelivery", webhook.GroupSource{GroupId: "group"}, webhook.LocationMessageContent{}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &weatherStub{}
			e := webhook.MessageEvent{Mode: "active", ReplyToken: "reply", Source: tc.source, Message: tc.message, DeliveryContext: &webhook.DeliveryContext{IsRedelivery: tc.redelivery}}
			r, handled, err := Handler(s).Handle(context.Background(), e)
			if err != nil {
				t.Fatal(err)
			}
			if handled != tc.want || (s.calls == 1) != tc.want {
				t.Fatalf("handled=%v calls=%d", handled, s.calls)
			}
			if handled && (r.Message == nil || s.lat != 25 || s.lon != 121) {
				t.Fatal("must query shared coordinates and reply")
			}
		})
	}
}

func TestWeatherFailureReplies(t *testing.T) {
	e := webhook.MessageEvent{Mode: "active", ReplyToken: "reply", Source: webhook.GroupSource{GroupId: "group"}, Message: webhook.LocationMessageContent{Latitude: 25, Longitude: 121}}
	for _, client := range []application.ForecastLookup{nil, &weatherStub{err: errors.New("upstream failure")}} {
		r, handled := ReplyForEvent(context.Background(), e, client)
		if !handled || r.Message == nil {
			t.Fatal("configuration and upstream failure must get a short reply")
		}
	}
}

func TestWeatherWebhookAuthority(t *testing.T) {
	const body = `{"events":[{"type":"message","mode":"active","replyToken":"location-reply","source":{"type":"group","groupId":"Caaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"message":{"type":"location","latitude":25,"longitude":121}}]}`
	for _, tc := range []struct {
		secret        string
		status, calls int
	}{{"channel", 200, 1}, {"other-channel", 401, 0}} {
		lookup := &weatherStub{}
		replies := 0
		handler := linetransport.WebhookHandler("channel", func(_ context.Context, token string, message messaging_api.MessageInterface) error {
			if token != "location-reply" || message == nil {
				t.Fatalf("unexpected reply: %q %T", token, message)
			}
			replies++
			return nil
		}, linetransport.Dispatch{Commands: []linetransport.Handler{Handler(lookup)}})
		mac := hmac.New(sha256.New, []byte(tc.secret))
		mac.Write([]byte(body))
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		req.Header.Set("X-Line-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		response := httptest.NewRecorder()
		handler(response, req)
		if response.Code != tc.status || lookup.calls != tc.calls || replies != tc.calls {
			t.Errorf("secret %q: status=%d lookups=%d replies=%d", tc.secret, response.Code, lookup.calls, replies)
		}
	}
}
