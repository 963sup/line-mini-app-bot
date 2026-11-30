package grouphttp

import (
	"context"
	"errors"
	"net/http"
	"time"

	groupdto "github.com/963sup/line-mini-app-bot/internal/business/team/application/dto"
	groupport "github.com/963sup/line-mini-app-bot/internal/business/team/application/port"
	groupentity "github.com/963sup/line-mini-app-bot/internal/business/team/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/groupapproval"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	transport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated"
)

type Authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}

func view(r groupentity.Group) generated.Group {
	return generated.Group{Id: r.ID, GroupId: r.GroupID, Name: r.Name, Status: generated.GroupStatus(r.Status), Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

type Catalog interface {
	Get(context.Context, string, string) (groupentity.Group, error)
	List(context.Context, string, string) (groupdto.Page, error)
}

type groupServer struct {
	approvals *groupapproval.Store
	verify    func(context.Context, string, string) (bool, error)
	service   Catalog
	auth      Authenticator
}

var _ httpapi.GroupServer = (*groupServer)(nil)

func Register(mux *http.ServeMux, service Catalog, auth Authenticator, approvals *groupapproval.Store, verify func(context.Context, string, string) (bool, error)) {
	httpapi.RegisterGroups(mux, &groupServer{service: service, auth: auth, approvals: approvals, verify: verify})
}

func (s *groupServer) ListGroups(w http.ResponseWriter, r *http.Request, params generated.ListGroupsParams) {
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	s.read(w, r, "", cursor, false)
}

func (s *groupServer) GetGroup(w http.ResponseWriter, r *http.Request, id string) {
	s.read(w, r, id, "", true)
}

func (s *groupServer) read(w http.ResponseWriter, r *http.Request, id, cursor string, detail bool) {
	service, auth := s.service, s.auth

	w.Header().Set("Cache-Control", "no-store")
	user, _, ok := auth.Authenticate(w, r)
	if !ok {
		return
	}
	if service == nil {
		transport.WriteAPIError(w, 503, "not_configured", "群組尚未啟用。")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if detail {

		if !lineid.ValidGroup(id) {
			writeError(w, groupentity.ErrNotFound)
			return
		}
		value, err := service.Get(ctx, user, id)
		if writeError(w, err) {
			return
		}
		transport.WriteJSON(w, 200, view(value))
		return
	}
	values := r.URL.Query()["cursor"]
	if len(values) > 1 || len(cursor) > 1024 {
		writeError(w, groupport.ErrCursor)
		return
	}
	page, err := service.List(ctx, user, cursor)
	if writeError(w, err) {
		return
	}
	items := make([]generated.Group, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, view(item))
	}
	transport.WriteJSON(w, 200, generated.EngineeringGroupPage{Items: items, NextCursor: page.NextCursor})
}

func writeError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, groupentity.ErrNotFound):
		transport.WriteServiceError(w, 404, "not_found", "找不到此群組。", err)
	case errors.Is(err, groupport.ErrCursor):
		transport.WriteServiceError(w, 400, "invalid_cursor", "分頁已失效，請重新查詢。", err)
	default:
		transport.WriteServiceError(w, 503, "unavailable", "暫時無法讀取群組，請重試。", err)
	}
	return true
}

func (s *groupServer) SetGroupBindingRequest(w http.ResponseWriter, r *http.Request, id string, requestId string) {
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.approvals == nil || s.verify == nil {
		transport.WriteAPIError(w, 503, "not_configured", "聊天室驗證尚未設定。")
		return
	}
	var input generated.SetGroupBindingRequestJSONBody
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if !transport.ReadJSON(w, r, &input, "申請內容無效。") {
		return
	}
	if !lineid.ValidGroup(id) {
		transport.WriteAPIError(w, 400, "invalid_input", "聊天室識別無效。")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	member, err := s.verify(ctx, id, actor)
	if err == nil && !member {
		err = groupapproval.ErrDenied
	}
	if err == nil {
		err = s.approvals.Record(ctx, id, requestId, actor, string(input.Kind), input.Target, string(input.Action))
	}
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, groupapproval.ErrInvalid):
		transport.WriteAPIError(w, 400, "invalid_input", "請確認聊天室、資源與申請編號。")
	case errors.Is(err, groupapproval.ErrDenied):
		transport.WriteAPIError(w, 404, "not_found", "找不到可操作的申請。")
	case errors.Is(err, groupapproval.ErrConflict):
		transport.WriteAPIError(w, 409, "conflict", "申請已失效或內容不同，請重新提出。")
	default:
		transport.WriteServiceError(w, 503, "unavailable", "暫時無法確認申請結果。", err)
	}
}
