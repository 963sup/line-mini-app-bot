package discussionhttp

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"time"

	discussionapp "github.com/963sup/line-mini-app-bot/internal/business/discussion/application"
	discussiondto "github.com/963sup/line-mini-app-bot/internal/business/discussion/application/dto"
	discussionentity "github.com/963sup/line-mini-app-bot/internal/business/discussion/domain/entity"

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
	discussionServer struct{ service *discussionapp.Service }
)

var _ httpapi.DiscussionServer = (*discussionServer)(nil)

func Register(mux *http.ServeMux, service *discussionapp.Service, auth Authenticator) {
	spec, err := httpapi.Spec()
	if err != nil {
		panic(err)
	}
	httpapi.RegisterDiscussions(mux, &discussionServer{service}, func(next http.Handler) http.Handler {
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
				httptransport.WriteRequestError(w, 400, "invalid_input", "請求資料不符合討論契約。", false)
			},
		})(next)
		return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			user, name, ok := auth.Authenticate(w, r)
			if !ok {
				return
			}
			if service == nil {
				httptransport.WriteAPIError(w, 503, "not_configured", "討論尚未啟用。")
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
				r.Body = http.MaxBytesReader(w, r.Body, 65536)
				if r.Method == http.MethodPost && len(r.Header.Values("Idempotency-Key")) != 1 {
					httptransport.WriteRequestError(w, 400, "invalid_input", "請提供唯一的重試識別碼。", false)
					return
				}
			}
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()
			validate.ServeHTTP(w, r.WithContext(authentication.WithPrincipal(ctx, authentication.Principal{ID: user, Name: name})))
		}))
	})
}

func view(i discussionentity.Discussion, actor string) publicapi.Discussion {
	ids := append([]string{}, i.LabelIDs...)
	return publicapi.Discussion{CanEdit: i.CanEdit(actor), Id: i.ID, RepositoryId: i.RepositoryID, Number: i.Number, Title: i.Title, Body: i.Body, AuthorId: i.AuthorID, Version: i.Version, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt, LabelIds: &ids}
}

func writeError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	code, status, message := "unavailable", 503, "討論結果尚未確認，請重新讀取；建立重試請沿用原識別碼。"
	switch {
	case errors.Is(err, discussionentity.ErrNotFound):
		code, status, message = "not_found", 404, "找不到此空間或討論。"
	case errors.Is(err, discussionentity.ErrForbidden):
		code, status, message = "forbidden", 403, "只有作者可以修改此討論或留言。"
	case errors.Is(err, discussionentity.ErrInput):
		code, status, message = "invalid_input", 400, "請確認標題、內容或標籤資料。"
	case errors.Is(err, discussionentity.ErrConflict):
		code, status, message = "version_conflict", 409, "討論已更新，請重新讀取後再操作。"
	case errors.Is(err, discussionentity.ErrCreationConflict):
		code, status, message = "idempotency_conflict", 409, "重試識別碼已用於不同內容，請先確認原討論。"
	}
	httptransport.WriteResourceError(w, status, code, message, err, code == "unavailable")
	return true
}

func (s *discussionServer) ListDiscussions(w http.ResponseWriter, r *http.Request, repositoryID string, params publicapi.ListDiscussionsParams) {
	f := discussiondto.Filter{}
	if params.Cursor != nil {
		f.Cursor = *params.Cursor
	}
	if params.Query != nil {
		f.Query = *params.Query
	}
	page, err := s.service.List(r.Context(), authentication.UserID(r.Context()), repositoryID, f)
	if writeError(w, err) {
		return
	}
	items := make([]publicapi.Discussion, 0, len(page.Items))
	for _, i := range page.Items {
		items = append(items, view(i, authentication.UserID(r.Context())))
	}
	httptransport.WriteJSON(w, 200, publicapi.DiscussionPage{Items: items, NextCursor: page.NextCursor})
}

func (s *discussionServer) GetDiscussion(w http.ResponseWriter, r *http.Request, repositoryID string, id string) {
	i, err := s.service.Get(r.Context(), authentication.UserID(r.Context()), repositoryID, id)
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 200, view(i, authentication.UserID(r.Context())))
	}
}

func (s *discussionServer) CreateDiscussion(w http.ResponseWriter, r *http.Request, repositoryID string, params publicapi.CreateDiscussionParams) {
	var input publicapi.DiscussionCreation
	if !httptransport.ReadJSON(w, r, &input, "討論資料無效。") {
		return
	}
	i, err := s.service.Create(r.Context(), authentication.UserID(r.Context()), repositoryID, params.IdempotencyKey, discussionentity.Content{Title: input.Title, Body: input.Body})
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 200, view(i, authentication.UserID(r.Context())))
	}
}

func (s *discussionServer) UpdateDiscussion(w http.ResponseWriter, r *http.Request, repositoryID string, id string, _ publicapi.UpdateDiscussionParams) {
	var input publicapi.DiscussionUpdate
	if !httptransport.ReadJSON(w, r, &input, "討論資料無效。") {
		return
	}
	i, err := s.service.Update(r.Context(), authentication.UserID(r.Context()), repositoryID, id, discussionentity.Update{Content: discussionentity.Content{Title: input.Title, Body: input.Body}, ExpectedVersion: input.ExpectedVersion, LabelIDs: input.LabelIds})
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 200, view(i, authentication.UserID(r.Context())))
	}
}

func commentView(c discussionentity.Comment, actor string) publicapi.DiscussionComment {
	return publicapi.DiscussionComment{CanEdit: c.CanEdit(actor), Id: c.ID, RepositoryId: c.RepositoryID, DiscussionId: c.DiscussionID, Body: c.Body, AuthorId: c.AuthorID, Version: c.Version, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

func (s *discussionServer) ListDiscussionComments(w http.ResponseWriter, r *http.Request, repositoryID string, id string, params publicapi.ListDiscussionCommentsParams) {
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	page, err := s.service.ListComments(r.Context(), authentication.UserID(r.Context()), repositoryID, id, cursor)
	if writeError(w, err) {
		return
	}
	items := make([]publicapi.DiscussionComment, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, commentView(item, authentication.UserID(r.Context())))
	}
	httptransport.WriteJSON(w, 200, publicapi.DiscussionCommentPage{Items: items, NextCursor: page.NextCursor})
}

func (s *discussionServer) CreateDiscussionComment(w http.ResponseWriter, r *http.Request, repositoryID string, id string, params publicapi.CreateDiscussionCommentParams) {
	var input publicapi.DiscussionCommentCreation
	if !httptransport.ReadJSON(w, r, &input, "討論資料無效。") {
		return
	}
	item, err := s.service.CreateComment(r.Context(), authentication.UserID(r.Context()), repositoryID, id, params.IdempotencyKey, input.Body)
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 200, commentView(item, authentication.UserID(r.Context())))
	}
}

func (s *discussionServer) UpdateDiscussionComment(w http.ResponseWriter, r *http.Request, repositoryID string, id string, commentID string, _ publicapi.UpdateDiscussionCommentParams) {
	var input publicapi.DiscussionCommentUpdate
	if !httptransport.ReadJSON(w, r, &input, "討論資料無效。") {
		return
	}
	item, err := s.service.UpdateComment(r.Context(), authentication.UserID(r.Context()), repositoryID, id, commentID, input.Body, input.ExpectedVersion)
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 200, commentView(item, authentication.UserID(r.Context())))
	}
}
