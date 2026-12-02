package governancehttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/transport/http"
)

type Authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}

type ErrorResponse struct {
	Cause         error
	Status        int
	Code, Message string
}

type ErrorResponses []ErrorResponse

func ResourceErrors(invalid, missing, conflict error) ErrorResponses {
	return ErrorResponses{
		{invalid, 400, "invalid_input", "請求資料無效。"},
		{missing, 404, "not_found", "找不到資源。"},
		{conflict, 409, "conflict", "資源已有其他管理歸屬。"},
	}
}

var errInvalidInput = errors.New("invalid request body")

func (responses ErrorResponses) Serve(w http.ResponseWriter, r *http.Request, auth Authenticator, configured bool, op func(context.Context, string) (any, error)) {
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
	case errors.Is(err, errInvalidInput):
		httptransport.WriteRequestError(w, 400, "invalid_input", "請求資料無效。", false)
	case err != nil:
		for _, response := range responses {
			if errors.Is(err, response.Cause) {
				httptransport.WriteRequestError(w, response.Status, response.Code, response.Message, false)
				return
			}
		}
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
		return errInvalidInput
	}
	return nil
}
