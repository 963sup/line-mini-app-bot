package labelhttp

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	"mime"
	"net/http"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/business/label"
	labelapp "github.com/963sup/line-mini-app-bot/internal/business/label/internal/application"
	labeldomain "github.com/963sup/line-mini-app-bot/internal/business/label/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"github.com/getkin/kin-openapi/openapi3filter"
	middleware "github.com/oapi-codegen/nethttp-middleware"
)

type (
	Authenticator interface {
		Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
	}
	labelServer struct {
		service *labelapp.Service
	}
)

var _ httpapi.LabelServer = (*labelServer)(nil)

func Register(mux *http.ServeMux, service *labelapp.Service, auth Authenticator) {
	spec, err := httpapi.Spec()
	if err != nil {
		panic(err)
	}
	httpapi.RegisterLabels(mux, &labelServer{service}, func(next http.Handler) http.Handler {
		document := *spec
		validate := middleware.OapiRequestValidatorWithOptions(&document, &middleware.Options{
			DoNotValidateServers: true,
			Options: openapi3filter.Options{AuthenticationFunc: func(ctx context.Context, _ *openapi3filter.AuthenticationInput) error {
				if _, ok := authentication.FromContext(ctx); !ok {
					return errors.New("unverified identity")
				}
				return nil
			}},
			ErrorHandlerWithOpts: func(_ context.Context, _ error, w http.ResponseWriter, _ *http.Request, _ middleware.ErrorHandlerOpts) {
				httptransport.WriteRequestError(w, 400, "invalid_input", "請求資料不符合標籤契約。", false)
			},
		})(next)
		return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			user, name, ok := httptransport.AuthenticatePublicRead(auth, w, r)
			if !ok {
				return
			}
			if service == nil {
				httptransport.WriteAPIError(w, 503, "not_configured", "標籤尚未啟用。")
				return
			}
			if r.Method == http.MethodHead {
				r = r.Clone(r.Context())
				r.Method = http.MethodGet
			}
			if !httptransport.ValidateUniqueQuery(w, r) {
				return
			}
			if r.Method == http.MethodPost || r.Method == http.MethodPatch {
				media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil || media != "application/json" {
					httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, 1024)
				if r.Method == http.MethodPost && len(r.Header.Values("Idempotency-Key")) != 1 {
					httptransport.WriteRequestError(w, 400, "invalid_input", "請提供唯一的重試識別碼。", false)
					return
				}
			}
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()
			httptransport.ServePublicRead(w, r, authentication.WithPrincipal(ctx, authentication.Principal{ID: user, Name: name}), auth, user, repository.WithDisclosure, validate)
		}))
	})
}

func view(item label.Label) publicapi.Label {
	return publicapi.Label{Id: item.ID, RepositoryId: item.RepositoryID, Name: item.Name, CreatedAt: item.CreatedAt}
}

func writeError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	code, status, message := "unavailable", 503, "標籤結果尚未確認，請重新載入；建立重試請沿用原識別碼。"
	switch {
	case errors.Is(err, labeldomain.ErrNotFound):
		code, status, message = "not_found", 404, "找不到此空間。"
	case errors.Is(err, labeldomain.ErrInput):
		code, status, message = "invalid_input", 400, "請確認40字以內的名稱或有效分頁；名稱不得含控制字元。"
	case errors.Is(err, labeldomain.ErrStaleName):
		code, status, message = "version_conflict", 409, "名稱已更新，請重新讀取。"
	case errors.Is(err, labeldomain.ErrNameConflict):
		code, status, message = "name_conflict", 409, "此空間已有同名標籤，請重新載入標籤。"
	case errors.Is(err, labeldomain.ErrCreationConflict):
		code, status, message = "idempotency_conflict", 409, "重試識別碼已用於不同名稱，請先確認原標籤。"
	}
	httptransport.WriteResourceError(w, status, code, message, err, code == "unavailable")
	return true
}

func (s *labelServer) ListLabels(w http.ResponseWriter, r *http.Request, repositoryID string, params publicapi.ListLabelsParams) {
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	page, err := s.service.List(r.Context(), authentication.UserID(r.Context()), repositoryID, cursor)
	if writeError(w, err) {
		return
	}
	items := make([]publicapi.Label, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, view(item))
	}
	httptransport.WriteJSON(w, 200, publicapi.LabelPage{Items: items, NextCursor: page.NextCursor})
}

func (s *labelServer) CreateLabel(w http.ResponseWriter, r *http.Request, repositoryID string, params publicapi.CreateLabelParams) {
	var input publicapi.LabelCreation
	if !httptransport.ReadJSON(w, r, &input, "標籤資料無效。") {
		return
	}
	item, err := s.service.Create(r.Context(), authentication.UserID(r.Context()), repositoryID, params.IdempotencyKey, input.Name)
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 200, view(item))
	}
}

func (s *labelServer) RenameLabel(w http.ResponseWriter, r *http.Request, repositoryID, id string) {
	var input publicapi.LabelRename
	if !httptransport.ReadJSON(w, r, &input, "標籤資料無效。") {
		return
	}
	item, err := s.service.Rename(r.Context(), authentication.UserID(r.Context()), repositoryID, id, input.ExpectedName, input.Name)
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 200, view(item))
	}
}
