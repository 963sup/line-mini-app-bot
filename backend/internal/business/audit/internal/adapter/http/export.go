package audithttp

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/963sup/line-mini-app-bot/internal/business/audit"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Exporter interface {
	Export(context.Context, string, audit.Scope, string, *audit.Filter) (*audit.ExportResult, error)
}

func (h Handler) CreateOrganizationAuditExport(w http.ResponseWriter, r *http.Request, id, export string) {
	h.export(w, r, audit.Scope{Kind: "organization", ID: id}, export, true)
}
func (h Handler) CreateEnterpriseAuditExport(w http.ResponseWriter, r *http.Request, id, export string) {
	h.export(w, r, audit.Scope{Kind: "enterprise", ID: id}, export, true)
}
func (h Handler) DownloadOrganizationAuditExport(w http.ResponseWriter, r *http.Request, id, export string) {
	h.export(w, r, audit.Scope{Kind: "organization", ID: id}, export, false)
}
func (h Handler) DownloadEnterpriseAuditExport(w http.ResponseWriter, r *http.Request, id, export string) {
	h.export(w, r, audit.Scope{Kind: "enterprise", ID: id}, export, false)
}

func (h Handler) export(w http.ResponseWriter, r *http.Request, scope audit.Scope, id string, create bool) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := h.Auth.Authenticate(w, r)
	if !ok {
		return
	}
	store, ok := h.Store.(Exporter)
	if !ok {
		httptransport.WriteAPIError(w, 503, "not_configured", "稽核匯出尚未設定。")
		return
	}
	var filter *audit.Filter
	if create {
		var input publicapi.AuditExportRange
		if err := governancehttp.Decode(r, w, &input); err != nil {
			httptransport.WriteAPIError(w, 400, "invalid_input", "匯出條件無效。")
			return
		}
		filter = &audit.Filter{From: input.From, Until: input.Until}
		if input.Action != nil {
			filter.Action = *input.Action
		}
		if input.RequestId != nil {
			filter.RequestID = *input.RequestId
		}
	}
	result, err := store.Export(r.Context(), actor, scope, id, filter)
	switch {
	case errors.Is(err, audit.ErrQuery):
		httptransport.WriteAPIError(w, 400, "invalid_input", "匯出條件無效。")
		return
	case errors.Is(err, audit.ErrNotFound):
		httptransport.WriteAPIError(w, 404, "not_found", "找不到匯出資源。")
		return
	case errors.Is(err, audit.ErrExportConflict):
		httptransport.WriteAPIError(w, 409, "conflict", "請縮小匯出範圍或建立新的匯出。")
		return
	case err != nil:
		httptransport.WriteResourceError(w, 503, "unavailable", "稽核匯出暫時無法使用。", err, true)
		return
	}
	guarded := httptransport.GuardReadDelivery(w, actor, func() (string, string, bool) { return h.Auth.Authenticate(w, r) }, func() (bool, error) {
		latest, err := store.Export(r.Context(), actor, scope, id, nil)
		if errors.Is(err, audit.ErrNotFound) || errors.Is(err, audit.ErrExportPolicy) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return slices.Equal(result.Events, latest.Events), nil
	})
	if create {
		e := result.Export
		httptransport.WriteJSON(guarded, http.StatusOK, publicapi.AuditExport{Id: e.ID, Count: e.Count, Watermark: e.Watermark, ExpiresAt: e.ExpiresAt})
		return
	}
	httptransport.WriteJSON(guarded, http.StatusOK, responsePage(result.Events, ""))
}
