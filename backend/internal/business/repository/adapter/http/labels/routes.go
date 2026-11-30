package labelhttp

import (
	repositoryApplicationLabels "github.com/963sup/line-mini-app-bot/internal/business/repository/application/labels"
	repositoryDomainEntityLabels "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity/labels"
)

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	transport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated"
	"github.com/getkin/kin-openapi/openapi3filter"
	middleware "github.com/oapi-codegen/nethttp-middleware"
)

type (
	Authenticator interface {
		Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
	}
	labelServer struct {
		service *repositoryApplicationLabels.Service
	}
)

var _ httpapi.LabelServer = (*labelServer)(nil)

func Register(mux *http.ServeMux, service *repositoryApplicationLabels.Service, auth Authenticator) {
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
				transport.WriteRequestError(w, 400, "invalid_input", "請求資料不符合標籤契約。", false)
			},
		})(next)
		return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			user, name, ok := auth.Authenticate(w, r)
			if !ok {
				return
			}
			if service == nil {
				transport.WriteAPIError(w, 503, "not_configured", "標籤尚未啟用。")
				return
			}
			if r.Method == http.MethodHead {
				r = r.Clone(r.Context())
				r.Method = http.MethodGet
			}
			if !transport.ValidateUniqueQuery(w, r) {
				return
			}
			if r.Method == http.MethodPost || r.Method == http.MethodPatch {
				media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil || media != "application/json" {
					transport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, 1024)
				if r.Method == http.MethodPost && len(r.Header.Values("Idempotency-Key")) != 1 {
					transport.WriteRequestError(w, 400, "invalid_input", "請提供唯一的重試識別碼。", false)
					return
				}
			}
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()
			validate.ServeHTTP(w, r.WithContext(authentication.WithPrincipal(ctx, authentication.Principal{ID: user, Name: name})))
		}))
	})
}

func view(item repositoryDomainEntityLabels.Label) generated.Label {
	return generated.Label{Id: item.ID, RepositoryId: item.RepositoryID, Name: item.Name, CreatedAt: item.CreatedAt}
}

func writeError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	code, status, message := "unavailable", 503, "標籤結果尚未確認，請重新載入；建立重試請沿用原識別碼。"
	switch {
	case errors.Is(err, repositoryDomainEntityLabels.ErrNotFound):
		code, status, message = "not_found", 404, "找不到此空間。"
	case errors.Is(err, repositoryDomainEntityLabels.ErrInput):
		code, status, message = "invalid_input", 400, "請確認40字以內的名稱或有效分頁；名稱不得含控制字元。"
	case errors.Is(err, repositoryDomainEntityLabels.ErrStaleName):
		code, status, message = "version_conflict", 409, "名稱已更新，請重新讀取。"
	case errors.Is(err, repositoryDomainEntityLabels.ErrNameConflict):
		code, status, message = "name_conflict", 409, "此空間已有同名標籤，請重新載入標籤。"
	case errors.Is(err, repositoryDomainEntityLabels.ErrCreationConflict):
		code, status, message = "idempotency_conflict", 409, "重試識別碼已用於不同名稱，請先確認原標籤。"
	}
	transport.WriteResourceError(w, status, code, message, err, code == "unavailable")
	return true
}

func (s *labelServer) ListLabels(w http.ResponseWriter, r *http.Request, repositoryId string, params generated.ListLabelsParams) {
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	page, err := s.service.List(r.Context(), authentication.UserID(r.Context()), repositoryId, cursor)
	if writeError(w, err) {
		return
	}
	items := make([]generated.Label, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, view(item))
	}
	transport.WriteJSON(w, 200, generated.LabelPage{Items: items, NextCursor: page.NextCursor})
}

func (s *labelServer) CreateLabel(w http.ResponseWriter, r *http.Request, repositoryId string, params generated.CreateLabelParams) {
	var input generated.LabelCreation
	if !transport.ReadJSON(w, r, &input, "標籤資料無效。") {
		return
	}
	item, err := s.service.Create(r.Context(), authentication.UserID(r.Context()), repositoryId, params.IdempotencyKey, input.Name)
	if !writeError(w, err) {
		transport.WriteJSON(w, 200, view(item))
	}
}

func (s *labelServer) RenameLabel(w http.ResponseWriter, r *http.Request, repositoryId, id string) {
	var input generated.LabelRename
	if !transport.ReadJSON(w, r, &input, "標籤資料無效。") {
		return
	}
	item, err := s.service.Rename(r.Context(), authentication.UserID(r.Context()), repositoryId, id, input.ExpectedName, input.Name)
	if !writeError(w, err) {
		transport.WriteJSON(w, 200, view(item))
	}
}
