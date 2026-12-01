package navigation

import (
	"context"
	"errors"
	"testing"

	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

func (trigger Menu) ReplyForEvent(event webhook.EventInterface, appURL, endpointURL string) linetransport.Reply {
	return trigger.parseMenu(event, trigger.routes()).reply(appURL, endpointURL)
}

func TestMiniAppPostbackReturnsDualEntryButtonsTemplate(t *testing.T) {
	t.Setenv("LINE_MINI_APP_WEB_URL", "https://attacker.example/miniapp")
	e := webhook.PostbackEvent{Mode: "active", ReplyToken: "reply", Source: webhook.GroupSource{GroupId: "group"}, Postback: &webhook.PostbackContent{Data: "action=miniapp"}}
	reply := (Menu{}).ReplyForEvent(e, "https://miniapp.line.me/123-test?route=projects", "https://app.example/miniapp?view=desktop")
	card, ok := reply.Message.(*messaging_api.TemplateMessage)
	if !ok || reply.Token != "reply" {
		t.Fatal("MINI App postback must return a buttons template")
	}
	action := card.Template.(*messaging_api.ButtonsTemplate).Actions[0].(*messaging_api.UriAction)
	if action.Uri != "https://miniapp.line.me/123-test?group=group&menu=group-setup&route=projects" || action.AltUri == nil || action.AltUri.Desktop != "https://app.example/miniapp?group=group&menu=group-setup&view=desktop" {
		t.Fatal("mobile and desktop destinations must remain separate")
	}
}

func TestMiniAppPostbackValidation(t *testing.T) {
	for _, data := range []string{"action=unknown", "action=miniapp&action=help", "action=miniapp&desktop=https://attacker.example"} {
		e := webhook.PostbackEvent{Mode: "active", ReplyToken: "reply", Source: webhook.UserSource{UserId: "user"}, Postback: &webhook.PostbackContent{Data: data}}
		if (Menu{}).ReplyForEvent(e, "https://miniapp.line.me/123-test", "https://app.example/miniapp").Message != nil {
			t.Fatal("only the exact supported postback is allowed")
		}
	}
	e := webhook.PostbackEvent{Mode: "standby", ReplyToken: "reply", Source: webhook.UserSource{UserId: "user"}, Postback: &webhook.PostbackContent{Data: "action=miniapp"}}
	if (Menu{}).ReplyForEvent(e, "https://miniapp.line.me/123-test", "https://app.example/miniapp").Message != nil {
		t.Fatal("standby event must remain silent")
	}
}

func TestGroupMenuLookup(t *testing.T) {
	event := webhook.PostbackEvent{Mode: "active", ReplyToken: "reply", Source: webhook.GroupSource{GroupId: "group"}, Postback: &webhook.PostbackContent{Data: "action=miniapp"}}
	unavailable := errors.New("repository unavailable")
	calls := 0
	handler := (Menu{}).Handler("https://example.org/miniapp", "", func(_ context.Context, group string) (string, error) {
		calls++
		if group != "group" {
			t.Fatalf("unexpected group %q", group)
		}
		return "", unavailable
	})
	reply, handled, err := handler.Handle(t.Context(), event)
	if !errors.Is(err, unavailable) || handled || reply.Message != nil || calls != 1 {
		t.Fatal("group lookup failure must be returned before replying")
	}
	event.Postback.Data = "action=unknown"
	reply, _, err = handler.Handle(t.Context(), event)
	if err != nil || reply.Message != nil || calls != 1 {
		t.Fatal("ignored postback must not query repository")
	}
}

func TestChatAndGroupMenu(t *testing.T) {
	const app = "https://miniapp.line.me/example"
	const repositoryID = "0123456789abcdef0123456789abcdef"
	lookups := 0
	handler := (Menu{}).Handler(app, "", func(_ context.Context, group string) (string, error) {
		lookups++
		if group != "group" {
			t.Fatalf("unexpected group %q", group)
		}
		return repositoryID, nil
	})
	user := webhook.UserSource{UserId: "user"}
	group := webhook.GroupSource{GroupId: "group", UserId: "user"}
	for _, source := range []webhook.SourceInterface{user, group} {
		e := webhook.MessageEvent{Source: source, Mode: "active", ReplyToken: "reply", Message: webhook.TextMessageContent{Text: "我剛剛忘了打卡"}}
		if reply, handled, err := handler.Handle(t.Context(), e); err != nil || handled || reply.Message != nil {
			t.Fatalf("general chat must remain quiet: %+v, %v", reply, err)
		}
		e.Message = webhook.TextMessageContent{Text: "功能"}
		reply, handled, err := handler.Handle(t.Context(), e)
		message, ok := reply.Message.(*messaging_api.TextMessage)
		if !handled || err != nil || !ok {
			t.Fatalf("explicit help must reply: %+v, %v", reply, err)
		}
		switch source.(type) {
		case webhook.UserSource:
			if message.QuickReply == nil || len(message.QuickReply.Items) != 10 || lookups != 0 {
				t.Fatal("private help should expose function shortcuts")
			}
		case webhook.GroupSource:
			if message.QuickReply == nil || len(message.QuickReply.Items) != 2 || lookups != 1 {
				t.Fatal("group help should expose two group links")
			}
			for i, want := range []string{app + "?group=group&menu=attendance", app + "?group=group&menu=group-setup"} {
				if got := message.QuickReply.Items[i].Action.(*messaging_api.UriAction).Uri; got != want {
					t.Fatalf("group link = %q, want %q", got, want)
				}
			}
		}
	}
	event := webhook.JoinEvent{Source: group, Mode: "active", ReplyToken: "reply"}
	if reply, handled, err := handler.Handle(t.Context(), event); err != nil || !handled || reply.Message == nil || lookups != 2 {
		t.Fatalf("group join must offer a setup entrance: %+v, %v", reply, err)
	}
}

func TestRichMenuFunctionPostbackOpensQuickReply(t *testing.T) {
	event := webhook.PostbackEvent{Mode: "active", ReplyToken: "reply", Source: webhook.UserSource{UserId: "user"}, Postback: &webhook.PostbackContent{Data: "action=menu"}}
	reply := (Menu{}).ReplyForEvent(event, "https://miniapp.line.me/example", "")
	message, ok := reply.Message.(*messaging_api.TextMessage)
	if !ok || reply.Token != "reply" || message.QuickReply == nil || len(message.QuickReply.Items) != 10 {
		t.Fatalf("function entrance must reply with personal shortcuts: %+v", reply)
	}
	for _, source := range []webhook.SourceInterface{
		webhook.GroupSource{GroupId: "group", UserId: "user"},
		webhook.RoomSource{RoomId: "room", UserId: "user"},
	} {
		event.Source = source
		if reply := (Menu{}).ReplyForEvent(event, "https://miniapp.line.me/example", ""); reply.Message != nil || reply.Token != "" {
			t.Errorf("function entrance must ignore %T postback: %+v", source, reply)
		}
	}
}

func TestFollowOpensPersonalNavigationOnce(t *testing.T) {
	event := webhook.FollowEvent{Source: webhook.UserSource{UserId: "user"}, Mode: "active", ReplyToken: "reply"}
	handler := (Menu{}).Handler("https://miniapp.line.me/example", "", nil)
	reply, handled, err := handler.Handle(t.Context(), event)
	if err != nil || !handled || reply.Token != "reply" {
		t.Fatal(reply, handled, err)
	}
	event.DeliveryContext = &webhook.DeliveryContext{IsRedelivery: true}
	if _, handled, err := handler.Handle(t.Context(), event); err != nil || handled {
		t.Fatal("redelivered follow sent another welcome", err)
	}
}

func TestStickerMenuExactMatch(t *testing.T) {
	trigger := Menu{StickerPackageID: "123", StickerID: "456"}
	makeEvent := func(pkg, id string) webhook.MessageEvent {
		return webhook.MessageEvent{Mode: "active", ReplyToken: "reply", Source: webhook.GroupSource{GroupId: "group"}, Message: webhook.StickerMessageContent{PackageId: pkg, StickerId: id}}
	}
	if _, ok := trigger.ReplyForEvent(makeEvent("123", "456"), "https://miniapp.line.me/example", "").Message.(*messaging_api.TextMessage); !ok {
		t.Fatal("matching sticker must show quick menu")
	}
	for _, tc := range [][2]string{{"123", "999"}, {"999", "456"}, {"", ""}} {
		if trigger.ReplyForEvent(makeEvent(tc[0], tc[1]), "", "").Message != nil {
			t.Fatal("unmatched sticker must stay silent")
		}
	}
	trigger.StickerID = ""
	if trigger.ReplyForEvent(makeEvent("123", "456"), "https://miniapp.line.me/example", "").Message != nil {
		t.Fatal("unconfigured sticker must stay silent")
	}
}

func TestRegistrationRejectsConflicts(t *testing.T) {
	first := route{command: "/menu", aliases: []string{"選單"}, action: "menu"}
	for name, second := range map[string]route{
		"command":  {command: " /MENU "},
		"alias":    {command: "/help", aliases: []string{"選單"}},
		"postback": {command: "/help", action: "menu"},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("conflicting registration accepted")
				}
			}()
			indexRoutes(first, second)
		})
	}
}
