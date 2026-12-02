package document

import (
	"context"
	"errors"
	"mime"
	"net/http"

	documentapp "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/document"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type (
	Authenticator interface {
		Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
	}
	Handler struct {
		Service *documentapp.DocumentTextService
	}
)

func Register(mux *http.ServeMux, service *documentapp.DocumentTextService, auth Authenticator) {
	httpapi.RegisterPDFTextExtraction(mux, &Handler{Service: service}, func(next http.Handler) http.Handler {
		return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			actor, name, ok := auth.Authenticate(w, r)
			if !ok {
				return
			}
			media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || media != "application/json" {
				httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
			next.ServeHTTP(w, r.WithContext(authentication.WithPrincipal(r.Context(), authentication.Principal{ID: actor, Name: name})))
		}))
	})
}

func (h *Handler) ExtractPopplerText(w http.ResponseWriter, r *http.Request, _ publicapi.ExtractPopplerTextParams) {
	var in publicapi.PopplerDocument
	if !httptransport.ReadJSON(w, r, &in, "PDF 資料無效或超過大小限制。") {
		return
	}
	if in.Filename == "" || len(in.Filename) > 255 || len(in.Data) == 0 || len(in.Data) > 8<<20 {
		httptransport.WriteAPIError(w, 400, "invalid_document", "請選擇 8 MiB 以內的非空 PDF。")
		return
	}
	text, err := h.Service.ExtractText(r.Context(), authentication.UserID(r.Context()), documentapp.Document{Filename: in.Filename, Data: in.Data})
	if err == nil {
		httptransport.WriteJSON(w, 200, publicapi.PopplerText{Text: text})
		return
	}
	status, code, message := 500, "conversion_failed", "PDF 轉換失敗。"
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		status, code, message = 504, "extraction_timeout", "PDF 轉換逾時，請縮小文件後再試。"
	case errors.Is(err, context.Canceled):
		return
	case errors.Is(err, documentapp.ErrExtractorUnavailable):
		status, code, message = 503, "tool_unavailable", "PDF 擷取工具尚未安裝。"
	case errors.Is(err, documentapp.ErrTextLimit):
		status, code, message = 422, "output_limit", "擷取文字超過 8 MiB 上限。"
	case errors.Is(err, documentapp.ErrDocumentPermission):
		status, code, message = 422, "pdf_permission", "PDF 權限不允許擷取文字。"
	case errors.Is(err, documentapp.ErrInvalidDocument):
		status, code, message = 400, "invalid_document", "PDF 無效、損壞或無法開啟。"
	case errors.Is(err, documentapp.ErrTextOutput):
		code, message = "output_failed", "無法讀取轉換輸出。"
	case errors.Is(err, documentapp.ErrTextEncoding):
		code, message = "invalid_encoding", "轉換輸出不是有效 UTF-8。"
	}
	httptransport.WriteAPIError(w, status, code, message)
}
