package grouphttp

import (
	"context"
	"errors"
	"net/http"
	"time"

	teamdto "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/dto"
	teamport "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/port"
	teamentity "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}

func view(r teamentity.Group) publicapi.Group {
	return publicapi.Group{Id: r.ID, GroupId: r.GroupID, Name: r.Name, Status: publicapi.GroupStatus(r.Status), Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

type Catalog interface {
	Get(context.Context, string, string) (teamentity.Group, error)
	List(context.Context, string, string) (teamdto.Page, error)
}

type groupServer struct {
	service Catalog
	auth    Authenticator
}

var _ httpapi.GroupServer = (*groupServer)(nil)

func Register(mux *http.ServeMux, service Catalog, auth Authenticator) {
	httpapi.RegisterGroups(mux, &groupServer{service: service, auth: auth})
}

func (s *groupServer) ListGroups(w http.ResponseWriter, r *http.Request, params publicapi.ListGroupsParams) {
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
		httptransport.WriteAPIError(w, 503, "not_configured", "群組尚未啟用。")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if detail {

		if !lineid.ValidGroup(id) {
			writeError(w, teamentity.ErrNotFound)
			return
		}
		value, err := service.Get(ctx, user, id)
		if writeError(w, err) {
			return
		}
		httptransport.WriteJSON(w, 200, view(value))
		return
	}
	values := r.URL.Query()["cursor"]
	if len(values) > 1 || len(cursor) > 1024 {
		writeError(w, teamport.ErrCursor)
		return
	}
	page, err := service.List(ctx, user, cursor)
	if writeError(w, err) {
		return
	}
	items := make([]publicapi.Group, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, view(item))
	}
	httptransport.WriteJSON(w, 200, publicapi.EngineeringGroupPage{Items: items, NextCursor: page.NextCursor})
}

func writeError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, teamentity.ErrNotFound):
		httptransport.WriteServiceError(w, 404, "not_found", "找不到此群組。", err)
	case errors.Is(err, teamport.ErrCursor):
		httptransport.WriteServiceError(w, 400, "invalid_cursor", "分頁已失效，請重新查詢。", err)
	default:
		httptransport.WriteServiceError(w, 503, "unavailable", "暫時無法讀取群組，請重試。", err)
	}
	return true
}
