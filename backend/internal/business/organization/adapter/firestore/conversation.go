package organizationdb

import (
	"context"
	"errors"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	enterprise "github.com/963sup/line-mini-app-bot/internal/business/enterprise/domain"
	organizationdto "github.com/963sup/line-mini-app-bot/internal/business/organization/application/dto"
	organizationentity "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type (
	pendingCreation struct {
		Kind    string
		Started int64
		Expires time.Time
	}
)

// Conversation commits the resource, prompt state and replay receipt together.
func (s Store) Conversation(ctx context.Context, user, eventID, text string, at time.Time) (*organizationdto.CreationReply, error) {
	text = strings.TrimSpace(text)
	now := time.Now()
	id := uuid.NewString()
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, organizationentity.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*organizationdto.CreationReply, error) {
		state := root.Collection("Conversations").Doc(firestorekey.Digest([]byte(user)))
		receipt := state.Collection("events").Doc(firestorekey.Digest([]byte(eventID)))
		var pending pendingCreation
		snap, e := tx.Get(state)
		if e == nil {
			if err := snap.DataTo(&pending); err != nil {
				return nil, err
			}
		} else if status.Code(e) != codes.NotFound {
			return nil, e
		} else if text != "建立組織" && text != "建立企業" {
			return nil, nil
		}
		snap, e = tx.Get(receipt)
		if e == nil {
			var reply organizationdto.CreationReply
			e = snap.DataTo(&reply)
			return &reply, e
		}
		if status.Code(e) != codes.NotFound {
			return nil, e
		}
		if at.UnixMilli() < pending.Started {
			return nil, nil
		}
		reply := organizationdto.CreationReply{}
		switch {
		case text == "建立組織" || text == "建立企業":
			kind := "organization"
			label := "組織"
			if text == "建立企業" {
				kind = "enterprise"
				label = "企業"
			}
			pending = pendingCreation{Started: at.UnixMilli()}
			if !at.Add(5 * time.Minute).After(now) {
				reply.Text = "建立流程已逾時，請重新輸入「" + text + "」。"
				break
			}
			if kind == "enterprise" {
				if s.CanCreateEnterprise == nil || s.CreateEnterprise == nil {
					reply.Text = "企業建立服務目前無法使用。"
					break
				}
				allowed, err := s.CanCreateEnterprise(tx, root, user)
				if err != nil {
					return nil, err
				}
				if !allowed {
					reply.Text = "帳號目前沒有可用的企業開通資格。"
					break
				}
			}
			pending.Kind = kind
			pending.Expires = at.Add(5 * time.Minute)
			reply.Text = "新" + label + "叫什麼名字？請在五分鐘內回覆名稱，或輸入「取消」。"
		case pending.Kind == "":
			return nil, nil
		case !pending.Expires.After(now):
			reply.Text = "建立流程已逾時，請重新輸入建立指令。"
			pending.Kind = ""
		case text == "取消":
			reply.Text = "已取消建立。"
			pending.Kind = ""
		case text == "" || len([]rune(text)) > 120:
			reply.Text = "請輸入 1 到 120 字的名稱，或輸入「取消」。"
		default:
			kind := pending.Kind
			reply.ID = id
			name := text
			if kind == "enterprise" {
				if s.CreateEnterprise == nil {
					reply = organizationdto.CreationReply{Text: "企業建立服務目前無法使用。"}
					pending.Kind = ""
					break
				}
				err := s.CreateEnterprise(tx, root, user, id, text)
				if errors.Is(err, enterprise.ErrProvisioningForbidden) {
					reply = organizationdto.CreationReply{Text: "帳號目前沒有可用的企業開通資格。"}
					pending.Kind = ""
					break
				}
				if err != nil {
					return nil, err
				}
			} else {
				if _, err := s.createOrganization(tx, root, user, id, text); err != nil {
					return nil, err
				}
			}
			reply.Text = "已建立「" + name + "」。"
			reply.Kind = kind
			pending.Kind = ""
		}
		pending.Started = at.UnixMilli()
		if err := tx.Set(state, pending); err != nil {
			return nil, err
		}
		return &reply, tx.Create(receipt, reply)
	})
}
