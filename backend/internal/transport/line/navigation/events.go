package navigation

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type menuRequest struct {
	token     string
	command   string
	groupID   string
	textReply string
}

type Menu struct {
	StickerPackageID, StickerID string
	PrivateActions              []PrivateAction
}

func (trigger Menu) routes() routes {
	entries := slices.Clone(commonRoutes)
	for _, a := range trigger.PrivateActions {
		entries = append(entries, route{command: "/" + a.Action, action: a.Action, privateText: true, privatePostback: true, textReply: a.Reply})
	}
	return indexRoutes(entries...)
}

func (trigger Menu) parseMenu(event webhook.EventInterface, menuRoutes routes) menuRequest {
	var source webhook.SourceInterface
	var command, token string
	switch e := event.(type) {
	case webhook.FollowEvent:
		user, ok := e.Source.(webhook.UserSource)
		if !ok || user.UserId == "" || !linetransport.CanReply(e.Mode, e.ReplyToken, e.DeliveryContext) {
			return menuRequest{}
		}
		return menuRequest{token: e.ReplyToken, command: "/menu"}
	case webhook.JoinEvent:
		group, ok := e.Source.(webhook.GroupSource)
		if !ok || group.GroupId == "" || !linetransport.CanReply(e.Mode, e.ReplyToken, e.DeliveryContext) {
			return menuRequest{}
		}
		return menuRequest{token: e.ReplyToken, command: "join", groupID: group.GroupId}
	case webhook.MessageEvent:
		if !linetransport.CanReply(e.Mode, e.ReplyToken, e.DeliveryContext) {
			return menuRequest{}
		}
		if sticker, ok := e.Message.(webhook.StickerMessageContent); ok {
			g, group := e.Source.(webhook.GroupSource)
			if !group || g.GroupId == "" || sticker.PackageId == "" || sticker.StickerId == "" ||
				sticker.PackageId != trigger.StickerPackageID || sticker.StickerId != trigger.StickerID {
				return menuRequest{}
			}
			return menuRequest{token: e.ReplyToken, command: "/menu", groupID: g.GroupId}
		}
		text, ok := e.Message.(webhook.TextMessageContent)
		if !ok {
			return menuRequest{}
		}
		source, token = e.Source, e.ReplyToken
		command = strings.ToLower(strings.TrimSpace(text.Text))
	case webhook.PostbackEvent:
		if !linetransport.CanReply(e.Mode, e.ReplyToken, e.DeliveryContext) || e.Postback == nil {
			return menuRequest{}
		}
		values, ok := linetransport.ParsePostback(e.Postback.Data)
		if !ok || len(values) != 1 {
			return menuRequest{}
		}
		entry, exists := menuRoutes.postback[values.Get("action")]
		if !exists {
			return menuRequest{}
		}
		if entry.privatePostback {
			if _, ok := e.Source.(webhook.UserSource); !ok {
				return menuRequest{}
			}
		}
		command = entry.command
		source, token = e.Source, e.ReplyToken
	default:
		return menuRequest{}
	}

	var groupID string
	switch s := source.(type) {
	case webhook.UserSource:
		if s.UserId == "" {
			return menuRequest{}
		}
	case webhook.GroupSource:
		if s.GroupId == "" {
			return menuRequest{}
		}
		groupID = s.GroupId
	default:
		return menuRequest{}
	}

	entry, ok := menuRoutes.text[command]
	if !ok || (groupID != "" && entry.privateText) {
		return menuRequest{}
	}
	return menuRequest{token: token, command: entry.command, groupID: groupID, textReply: entry.textReply}
}

func (m menuRequest) reply(appURL, endpointURL string, ids ...string) linetransport.Reply {
	reply := linetransport.Reply{Token: m.token}
	switch m.command {
	case "join":
		reply.Message = groupWelcome(appURL, m.groupID, ids...)
	case "/menu", "/help":
		if m.groupID == "" {
			reply.Message = privateMenu(appURL)
		} else {
			reply.Message = groupMenu(appURL, m.groupID, ids...)
		}
	case "/miniapp":
		if m.groupID != "" {
			appURL = FeatureURL(appURL, "group-setup", m.groupID)
			endpointURL = FeatureURL(endpointURL, "group-setup", m.groupID)
		}
		reply.Message = MiniApp(appURL, endpointURL)
	default:
		if m.textReply != "" {
			reply.Message = &messaging_api.TextMessage{Text: m.textReply}
		}
	}
	return reply
}

func (trigger Menu) Handler(appURL, endpointURL string, lookup func(context.Context, string) (string, error)) linetransport.Handler {
	menuRoutes := trigger.routes()
	return linetransport.Handler{Owner: "navigation", Commands: slices.Sorted(maps.Keys(menuRoutes.text)), Postbacks: slices.Sorted(maps.Keys(menuRoutes.postback)), Handle: func(ctx context.Context, event webhook.EventInterface) (linetransport.Reply, bool, error) {
		menu := trigger.parseMenu(event, menuRoutes)
		if menu.token == "" {
			return linetransport.Reply{}, false, nil
		}
		if menu.groupID != "" && lookup != nil {
			id, err := lookup(ctx, menu.groupID)
			if err != nil {
				return linetransport.Reply{}, false, err
			}
			return menu.reply(appURL, endpointURL, id), true, nil
		}
		return menu.reply(appURL, endpointURL), true, nil
	}}
}

type route struct {
	command         string
	aliases         []string
	action          string
	privateText     bool
	privatePostback bool
	textReply       string
}

type routes struct {
	text     map[string]route
	postback map[string]route
}

func indexRoutes(entries ...route) routes {
	r := routes{map[string]route{}, map[string]route{}}
	for _, entry := range entries {
		for _, name := range append([]string{entry.command}, entry.aliases...) {
			key := strings.ToLower(strings.TrimSpace(name))
			if previous, exists := r.text[key]; exists {
				panic(fmt.Sprintf("LINE navigation command %q registered by %q and %q", key, previous.command, entry.command))
			}
			r.text[key] = entry
		}
		if entry.action != "" {
			if previous, exists := r.postback[entry.action]; exists {
				panic(fmt.Sprintf("LINE navigation postback %q registered by %q and %q", entry.action, previous.command, entry.command))
			}
			r.postback[entry.action] = entry
		}
	}
	return r
}

var commonRoutes = []route{
	{command: "/menu", aliases: []string{"選單", "功能"}, action: "menu", privatePostback: true},
	{command: "/help", action: "help"},
	{command: "/miniapp", action: "miniapp"},
}

// PrivateAction serves a private postback and its existing slash command.
type PrivateAction struct{ Action, Reply string }
