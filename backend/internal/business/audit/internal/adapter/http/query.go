package audithttp

import (
	"context"
	"errors"
	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	"net/http"
	"slices"

	"github.com/963sup/line-mini-app-bot/internal/business/audit"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Reader interface {
	ListPage(context.Context, string, audit.Scope, audit.Filter, *string) ([]audit.Event, string, error)
}

type Handler struct {
	Auth  governancehttp.Authenticator
	Store Reader
}

func (h Handler) ListOrganizationAuditLog(w http.ResponseWriter, r *http.Request, id string, params publicapi.ListOrganizationAuditLogParams) {
	h.list(w, r, audit.Scope{Kind: "organization", ID: id}, params)
}

func (h Handler) ListEnterpriseAuditLog(w http.ResponseWriter, r *http.Request, id string, params publicapi.ListEnterpriseAuditLogParams) {
	h.list(w, r, audit.Scope{Kind: "enterprise", ID: id}, publicapi.ListOrganizationAuditLogParams(params))
}

func (h Handler) list(w http.ResponseWriter, r *http.Request, scope audit.Scope, params publicapi.ListOrganizationAuditLogParams) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := h.Auth.Authenticate(w, r)
	if !ok {
		return
	}
	if h.Store == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "稽核服務尚未設定。")
		return
	}
	filter := audit.Filter{Limit: 25}
	if params.Action != nil {
		filter.Action = *params.Action
	}
	if params.RequestId != nil {
		filter.RequestID = *params.RequestId
	}
	if params.From != nil {
		filter.From = params.From.UTC()
	}
	if params.Until != nil {
		filter.Until = params.Until.UTC()
	}
	if params.Limit != nil {
		filter.Limit = *params.Limit
	}
	if len(filter.Action) > 128 || len(filter.RequestID) > 128 {
		httptransport.WriteAPIError(w, 400, "invalid_input", "查詢條件無效。")
		return
	}
	list := func() ([]audit.Event, string, error) {
		return h.Store.ListPage(r.Context(), actor, scope, filter, params.Cursor)
	}
	events, next, err := list()
	switch {
	case errors.Is(err, audit.ErrQuery):
		httptransport.WriteAPIError(w, 400, "invalid_input", "查詢條件無效。")
		return
	case errors.Is(err, audit.ErrNotFound):
		httptransport.WriteAPIError(w, 404, "not_found", "找不到資源。")
		return
	case err != nil:
		httptransport.WriteResourceError(w, 503, "unavailable", "暫時無法讀取稽核紀錄。", err, true)
		return
	}
	response := responsePage(events, next)
	guarded := httptransport.GuardReadDelivery(w, actor, func() (string, string, bool) { return h.Auth.Authenticate(w, r) }, func() (bool, error) {
		latest, latestCursor, err := list()
		if errors.Is(err, audit.ErrNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return next == latestCursor && slices.Equal(events, latest), nil
	})
	httptransport.WriteJSON(guarded, http.StatusOK, response)
}

// Generated optional fields distinguish absence from populated audit metadata.
func optional[T ~string | ~int64](value T) *T {
	var zero T
	if value == zero {
		return nil
	}
	return &value
}

func responsePage(events []audit.Event, next string) publicapi.AuditPage {
	response := publicapi.AuditPage{Events: make([]publicapi.AuditEvent, 0, len(events))}
	for _, e := range events {
		response.Events = append(response.Events, publicapi.AuditEvent{Id: e.ID, Action: e.Action, Actor: e.Actor, Resource: e.Resource, Result: e.Result, At: e.At, ScopeId: e.ScopeID, ScopeType: e.ScopeType,
			RequestId: optional(e.RequestID), Revision: optional(e.Revision), PreviousRole: optional(e.PreviousRole), Role: optional(e.Role), PreviousStatus: optional(e.PreviousStatus), Status: optional(e.Status), PreviousVisibility: optional(e.PreviousVisibility), Visibility: optional(e.Visibility),
			PreviousEnterpriseId: optional(e.PreviousEnterpriseID), EnterpriseId: optional(e.EnterpriseID)})
	}
	response.NextCursor = optional(next)
	return response
}
