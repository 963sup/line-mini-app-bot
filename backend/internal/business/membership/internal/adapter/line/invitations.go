// Package membershipline adapts verified private LINE messages to Membership.
package membershipline

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	"strings"

	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/internal/application"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

// InvitationCode binds a retry to the same channel, actor, and verified event.
func InvitationCode(channel, secret, actor, event string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(firestorekey.Encode("membership-invitation-v1", channel, actor, event)))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func Handler(service *membershipapp.Service) linetransport.Handler {
	return linetransport.Handler{
		Owner: "membership", Commands: []string{"邀請加入", "邀請庫協作", "接受邀請", "拒絕邀請", "撤銷邀請"},
		Failure: "membership temporarily unavailable", RetryOnSendFailure: true,
		Handle: func(ctx context.Context, event webhook.EventInterface) (linetransport.Reply, bool, error) {
			m, ok := event.(webhook.MessageEvent)
			if !ok || m.Mode != "active" || m.ReplyToken == "" || m.WebhookEventId == "" {
				return linetransport.Reply{}, false, nil
			}
			source, private := m.Source.(webhook.UserSource)
			message, text := m.Message.(webhook.TextMessageContent)
			if !private || !text || source.UserId == "" {
				return linetransport.Reply{}, false, nil
			}
			args := strings.Fields(message.Text)
			if len(args) == 0 {
				return linetransport.Reply{}, false, nil
			}
			switch args[0] {
			case "邀請加入", "邀請庫協作", "接受邀請", "拒絕邀請", "撤銷邀請":
			default:
				return linetransport.Reply{}, false, nil
			}
			reply := func(text string) (linetransport.Reply, bool, error) {
				return linetransport.Reply{Token: m.ReplyToken, Message: &messaging_api.TextMessage{Text: text}}, true, nil
			}
			arity := 2
			switch args[0] {
			case "邀請加入":
				arity = 3
			case "邀請庫協作":
				arity = 4
			}
			if len(args) != arity {
				return reply("請輸入「邀請加入 組織ID 帳戶名稱」、「邀請庫協作 儲存庫ID 帳戶名稱 角色」、「接受邀請 邀請碼」、「拒絕邀請 邀請碼」或「撤銷邀請 邀請碼」。")
			}
			if service == nil {
				return reply("邀請服務目前無法使用。")
			}
			if arity == 2 {
				raw, err := base64.RawURLEncoding.DecodeString(args[1])
				if err != nil || len(raw) != 32 || base64.RawURLEncoding.EncodeToString(raw) != args[1] {
					return reply("邀請碼無效。")
				}
			}
			var err error
			switch args[0] {
			case "邀請加入", "邀請庫協作":
				var code string
				if args[0] == "邀請庫協作" {
					code, err = service.InviteRepository(ctx, source.UserId, m.WebhookEventId, args[1], args[2], args[3])
				} else {
					code, err = service.Invite(ctx, source.UserId, m.WebhookEventId, args[1], args[2])
				}
				if err == nil {
					return reply("將下面這行私訊給對方，請對方傳給官方帳號。邀請七日有效，限指定帳戶接受。\n\n接受邀請 " + code)
				}
			case "接受邀請":
				err = service.Accept(ctx, source.UserId, m.WebhookEventId, args[1])
				if err == nil {
					return reply("已接受邀請。")
				}
			case "拒絕邀請":
				err = service.Decline(ctx, source.UserId, args[1])
				if err == nil {
					return reply("已拒絕邀請。")
				}
			case "撤銷邀請":
				err = service.Revoke(ctx, source.UserId, args[1])
				if err == nil {
					return reply("已撤銷邀請。")
				}
			}
			switch {
			case errors.Is(err, membershipapp.ErrPendingInvitation):
				return reply("這個帳戶已有待處理的邀請。")
			case errors.Is(err, membershipapp.ErrAlreadyMember):
				return reply("受邀帳戶已經是這個組織的成員。")
			case errors.Is(err, membership.ErrForbidden), errors.Is(err, membershipapp.ErrUnavailableInvitation):
				return reply("這筆邀請無法操作，請向邀請管理者確認。")
			default:
				return linetransport.Reply{}, true, err
			}
		},
	}
}
