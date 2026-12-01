package governancehttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	enterprise "github.com/963sup/line-mini-app-bot/internal/business/enterprise/domain"
	organizationentity "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
)

type Authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}

func Serve(w http.ResponseWriter, r *http.Request, auth Authenticator, configured bool, op func(context.Context, string) (any, error)) {
	user, _, ok := auth.Authenticate(w, r)
	if !ok {
		return
	}
	if !configured {
		httptransport.WriteRequestError(w, 503, "not_configured", "組織服務尚未設定。", false)
		return
	}
	result, err := op(r.Context(), user)
	switch {
	case errors.Is(err, enterprise.ErrProvisioningForbidden):
		httptransport.WriteRequestError(w, 403, "forbidden", "帳號尚無企業開通資格。", false)
	case errors.Is(err, organizationentity.ErrInvalid), errors.Is(err, enterprise.ErrInvalid):
		httptransport.WriteRequestError(w, 400, "invalid_input", "請求資料無效。", false)
	case errors.Is(err, organizationentity.ErrNotFound), errors.Is(err, enterprise.ErrNotFound):
		httptransport.WriteRequestError(w, 404, "not_found", "找不到資源。", false)
	case errors.Is(err, enterprise.ErrLastOwner):
		httptransport.WriteRequestError(w, 409, "conflict", "企業須保留至少一位有效 Owner。", false)
	case errors.Is(err, enterprise.ErrMembershipConflict):
		httptransport.WriteRequestError(w, 409, "conflict", "資格版本或操作內容已變更，請重新讀取企業。", false)
	case errors.Is(err, organizationentity.ErrConflict), errors.Is(err, enterprise.ErrConflict):
		httptransport.WriteRequestError(w, 409, "conflict", "資源已有其他管理歸屬。", false)
	case err != nil:
		httptransport.WriteResourceError(w, 503, "unavailable", "暫時無法完成操作。", err, true)
	case result == nil:
		w.WriteHeader(204)
	default:
		httptransport.WriteJSON(w, 200, result)
	}
}

func Decode(r *http.Request, w http.ResponseWriter, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(&struct{}{}) != io.EOF {
		return organizationentity.ErrInvalid
	}
	return nil
}
