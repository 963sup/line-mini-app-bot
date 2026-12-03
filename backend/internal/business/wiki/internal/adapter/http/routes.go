package wikihttp

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	"mime"
	"net/http"
	"time"

	wikiapp "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/application"
	wikimodel "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/domain"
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
	wikiServer struct {
		service *wikiapp.Service
	}
)

var _ httpapi.WikiServer = (*wikiServer)(nil)

func Register(mux *http.ServeMux, service *wikiapp.Service, auth Authenticator) {
	spec, err := httpapi.Spec()
	if err != nil {
		panic(err)
	}
	httpapi.RegisterWiki(mux, &wikiServer{service}, func(next http.Handler) http.Handler {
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
				httptransport.WriteRequestError(w, 400, "invalid_input", "請求資料不符合Wiki契約。", false)
			},
		})(next)
		return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			user, name, ok := httptransport.AuthenticatePublicRead(auth, w, r)
			if !ok {
				return
			}
			if service == nil {
				httptransport.WriteAPIError(w, 503, "not_configured", "Wiki尚未啟用。")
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
				r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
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

func writeError(w http.ResponseWriter, e error) bool {
	if e == nil {
		return false
	}
	switch {
	case errors.Is(e, wikimodel.ErrNotFound):
		httptransport.WriteRequestError(w, 404, "not_found", "找不到知識庫或頁面。", false)
	case errors.Is(e, wikimodel.ErrInput):
		httptransport.WriteRequestError(w, 400, "invalid_input", "請確認標題、內容或分頁參數。", false)
	case errors.Is(e, wikimodel.ErrConflict):
		var result publicapi.APIError
		var reason publicapi.APIErrorErrorConflictReason
		result.Error.Code = "conflict"
		retrySameRequest := false
		result.Error.RetrySameRequest = &retrySameRequest
		result.Error.Message = "請核對後再儲存。"
		switch {
		case errors.Is(e, wikimodel.ErrVersion):
			reason, result.Error.Message = publicapi.StaleVersion, "頁面已有新版本，請比對後再儲存。"
		case errors.Is(e, wikimodel.ErrTitle):
			reason, result.Error.Message = publicapi.DuplicateTitle, "標題已被使用，請修改標題。"
		case errors.Is(e, wikimodel.ErrReplay):
			reason, result.Error.Message = publicapi.CreationKey, "建立識別碼已使用，請核對原建立請求。"
		case errors.Is(e, wikimodel.ErrLimit):
			reason, result.Error.Message = publicapi.VersionLimit, "頁面版本已達上限。"
		}
		if reason != "" {
			result.Error.ConflictReason = &reason
		}
		httptransport.WriteJSON(w, http.StatusConflict, result)
	default:
		httptransport.WriteRequestError(w, 503, "unavailable", "暫時無法存取知識庫。", true)
	}
	return true
}

func page(p wikimodel.Page) publicapi.WikiPage {
	return publicapi.WikiPage{Id: p.ID, Title: p.Title, Body: p.Body, Version: p.Version, Author: (*publicapi.PublicAttribution)(p.Author), UpdatedAt: p.UpdatedAt}
}

func (s *wikiServer) GetWikiPage(w http.ResponseWriter, r *http.Request, rid, id string) {
	p, e := s.service.Get(r.Context(), authentication.UserID(r.Context()), rid, id)
	if !writeError(w, e) {
		httptransport.WriteJSON(w, 200, page(p))
	}
}

func (s *wikiServer) ListWikiPages(w http.ResponseWriter, r *http.Request, rid string, params publicapi.ListWikiPagesParams) {
	s.list(w, r, rid, "", params.Cursor)
}

func (s *wikiServer) ListWikiRevisions(w http.ResponseWriter, r *http.Request, rid, id string, params publicapi.ListWikiRevisionsParams) {
	s.list(w, r, rid, id, params.Cursor)
}

func (s *wikiServer) list(w http.ResponseWriter, r *http.Request, rid, id string, cursor *string) {
	token := ""
	if cursor != nil {
		token = *cursor
	}
	items, next, e := s.service.List(r.Context(), authentication.UserID(r.Context()), rid, id, token)
	if writeError(w, e) {
		return
	}
	if id == "" {
		out := publicapi.WikiDirectory{Items: []publicapi.WikiSummary{}, NextCursor: next}
		for _, p := range items {
			out.Items = append(out.Items, publicapi.WikiSummary{Id: p.ID, Title: p.Title, Version: p.Version, UpdatedAt: p.UpdatedAt, Author: (*publicapi.PublicAttribution)(p.Author)})
		}
		httptransport.WriteJSON(w, 200, out)
		return
	}
	out := publicapi.WikiHistory{Items: []publicapi.WikiPage{}, NextCursor: next}
	for _, p := range items {
		out.Items = append(out.Items, page(p))
	}
	httptransport.WriteJSON(w, 200, out)
}

func (s *wikiServer) CreateWikiPage(w http.ResponseWriter, r *http.Request, rid string, params publicapi.CreateWikiPageParams) {
	var in publicapi.WikiCreation
	if !httptransport.ReadJSON(w, r, &in, "頁面資料無效。") {
		return
	}
	s.save(w, r, rid, "", params.IdempotencyKey, 0, in.Title, in.Body)
}

func (s *wikiServer) UpdateWikiPage(w http.ResponseWriter, r *http.Request, rid, id string) {
	var in publicapi.WikiUpdate
	if !httptransport.ReadJSON(w, r, &in, "頁面資料無效。") {
		return
	}
	s.save(w, r, rid, id, "", in.ExpectedVersion, in.Title, in.Body)
}

func (s *wikiServer) save(w http.ResponseWriter, r *http.Request, rid, id, key string, v int64, title, body string) {
	p, e := s.service.Save(r.Context(), authentication.UserID(r.Context()), rid, id, key, v, title, body)
	if !writeError(w, e) {
		httptransport.WriteJSON(w, 200, page(p))
	}
}
