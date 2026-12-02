package authorizationhttp

import (
	"context"
	"errors"
	"net/http"
	"time"

	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	authorizationapp "github.com/963sup/line-mini-app-bot/internal/business/authorization/internal/application"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Handler struct {
	Auth interface {
		Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
	}
	Approvals *authorizationapp.RoomApprovals
}

func (s Handler) SetGroupBindingRequest(w http.ResponseWriter, r *http.Request, id string, requestID string) {
	actor, _, ok := s.Auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.Approvals == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "聊天室驗證尚未設定。")
		return
	}
	var input publicapi.SetGroupBindingRequestJSONBody
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if !httptransport.ReadJSON(w, r, &input, "申請內容無效。") {
		return
	}
	if !lineid.ValidGroup(id) {
		httptransport.WriteAPIError(w, 400, "invalid_input", "聊天室識別無效。")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	err := s.Approvals.Submit(ctx, authorizationdomain.Binding{Group: id, Request: requestID, Actor: actor, Kind: string(input.Kind), Target: input.Target}, string(input.Action))
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, authorizationdomain.ErrInvalid):
		httptransport.WriteAPIError(w, 400, "invalid_input", "請確認聊天室、資源與申請編號。")
	case errors.Is(err, authorizationdomain.ErrDenied):
		httptransport.WriteAPIError(w, 404, "not_found", "找不到可操作的申請。")
	case errors.Is(err, authorizationdomain.ErrConflict):
		httptransport.WriteAPIError(w, 409, "conflict", "申請已失效或內容不同，請重新提出。")
	default:
		httptransport.WriteServiceError(w, 503, "unavailable", "暫時無法確認申請結果。", err)
	}
}
