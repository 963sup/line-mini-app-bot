package projecthttp

import (
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
	projectapp "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application"
	projectdto "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/dto"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"strings"
	"time"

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
	projectServer struct{ service *projectapp.Service }
)

var _ httpapi.OwnerProjectServer = (*projectServer)(nil)

func Register(mux *http.ServeMux, service *projectapp.Service, auth Authenticator) {
	spec, err := httpapi.Spec()
	if err != nil {
		panic(err)
	}
	wrap := func(next http.Handler) http.Handler {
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
				httptransport.WriteRequestError(w, 400, "invalid_input", "請求資料不符合專案契約。", false)
			},
		})(next)
		return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			authenticate := auth.Authenticate
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				switch {
				case strings.HasSuffix(r.URL.Path, "/grants"), strings.HasSuffix(r.URL.Path, "/reference-state"), strings.HasSuffix(r.URL.Path, "/inspection-submissions"):
				default:
					authenticate = func(w http.ResponseWriter, r *http.Request) (string, string, bool) {
						return httptransport.AuthenticatePublicRead(auth, w, r)
					}
				}
			}
			user, name, ok := authenticate(w, r)
			if !ok {
				return
			}
			if service == nil {
				httptransport.WriteAPIError(w, 503, "not_configured", "專案尚未啟用。")
				return
			}
			if r.Method == http.MethodHead {
				r = r.Clone(r.Context())
				r.Method = http.MethodGet
			}
			if !httptransport.ValidateUniqueQuery(w, r) {
				return
			}
			if r.Method == http.MethodPost || r.Method == http.MethodPatch || r.Method == http.MethodPut {
				media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil || media != "application/json" {
					httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, 65536)
				if r.Method == http.MethodPost && !strings.HasSuffix(r.URL.Path, "/items") && !strings.HasSuffix(r.URL.Path, "/references") && !strings.HasSuffix(r.URL.Path, "/inspection-submissions") && len(r.Header.Values("Idempotency-Key")) != 1 {
					httptransport.WriteRequestError(w, 400, "invalid_input", "請提供唯一的重試識別碼。", false)
					return
				}
			}
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()
			httptransport.ServePublicRead(w, r, authentication.WithPrincipal(ctx, authentication.Principal{ID: user, Name: name}), auth, user, withDisclosure, validate)
		}))
	}
	httpapi.RegisterOwnerProjects(mux, &projectServer{service}, wrap)
}

func view(i projectDomainEntity.Project, actor string) publicapi.Project {
	if i.LinkedRepositoryIDs == nil {
		i.LinkedRepositoryIDs = []string{}
	}
	var source *string
	if i.DefaultRepositoryID != "" {
		source = &i.DefaultRepositoryID
	}
	settings := publicapi.ProjectSettings{Fields: []publicapi.ProjectField{}, Views: []publicapi.ProjectView{}}
	for _, f := range i.Settings.Fields {
		settings.Fields = append(settings.Fields, publicapi.ProjectField{Id: f.ID, Name: f.Name, Options: append([]string{}, f.Options...)})
	}
	for _, v := range i.Settings.Views {
		settings.Views = append(settings.Views, publicapi.ProjectView{Id: v.ID, Name: v.Name, FieldId: v.FieldID})
	}
	creator, owner := i.CreatorID, i.OwnerID
	if actor == "" || i.Visibility == "public" && !i.ViewerRole.CanWrite() {
		creator = ""
		if owner != actor {
			owner = ""
		}
	}
	var ownerID *string
	if owner != "" {
		ownerID = &owner
	}
	visibility := publicapi.ProjectVisibility(i.Visibility)
	return publicapi.Project{Visibility: &visibility, CanManage: i.ViewerRole == projectDomainEntity.Admin, Settings: &settings, CanEdit: i.CanEdit(actor), Id: i.ID, Title: i.Title, Body: i.Body, CreatorId: creator, Version: i.Version, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt, IssueCount: i.IssueCount, CompletedIssueCount: i.CompletedIssueCount, OwnerId: ownerID, DefaultRepositoryId: source, LinkedRepositoryIds: &i.LinkedRepositoryIDs, SourceAvailable: &i.SourceAvailable}
}

func writeError(w http.ResponseWriter, e error) bool {
	if e == nil {
		return false
	}
	code, status, message := "unavailable", 503, "結果尚未確認，請重新讀取；建立請沿用原鍵重試。"
	switch {
	case errors.Is(e, projectDomainEntity.ErrInput):
		code, status, message = "invalid_input", 400, "輸入或來源引用無效。"
	case errors.Is(e, projectcontract.ErrNotFound):
		code, status, message = "not_found", 404, "找不到此資源。"
	case errors.Is(e, projectDomainEntity.ErrForbidden):
		code, status, message = "forbidden", 403, "目前專案權限不足。"
	case errors.Is(e, projectDomainEntity.ErrInspectionPending):
		code, status, message = "conflict", 409, "已有待審送件，請查看驗收紀錄。"
	case errors.Is(e, projectDomainEntity.ErrInspectionHistory):
		code, status, message = "conflict", 409, "此引用有驗收紀錄，無法移除。"
	case errors.Is(e, projectDomainEntity.ErrConflict):
		code, status, message = "version_conflict", 409, "版本已更新，請重新讀取。"
	case errors.Is(e, projectDomainEntity.ErrCreationConflict):
		code, status, message = "idempotency_conflict", 409, "建立識別碼已用於不同內容，請確認原紀錄。"
	}
	httptransport.WriteResourceError(w, status, code, message, e, code == "unavailable")
	return true
}

func (s *projectServer) ListOwnerProjects(w http.ResponseWriter, r *http.Request, ownerType, ownerID string, p publicapi.ListOwnerProjectsParams) {
	cursor := ""
	if p.Cursor != nil {
		cursor = *p.Cursor
	}
	page, e := readForDelivery(r, func() (projectdto.Page, error) {
		return s.service.List(r.Context(), authentication.UserID(r.Context()), ownerType, ownerID, cursor)
	})
	if writeError(w, e) {
		return
	}
	items := make([]publicapi.Project, 0, len(page.Items))
	for _, i := range page.Items {
		items = append(items, view(i, authentication.UserID(r.Context())))
	}
	httptransport.WriteJSON(w, 200, publicapi.ProjectPage{Items: items, NextCursor: page.NextCursor})
}

func (s *projectServer) GetOwnerProject(w http.ResponseWriter, r *http.Request, ownerType, ownerID, id string) {
	i, e := s.service.Get(r.Context(), authentication.UserID(r.Context()), ownerType, ownerID, id)
	if !writeError(w, e) {
		s.writeProject(w, r, ownerType, ownerID, i)
	}
}

func (s *projectServer) UpdateOwnerProject(w http.ResponseWriter, r *http.Request, ownerType, ownerID, id string, _ publicapi.UpdateOwnerProjectParams) {
	var input publicapi.ProjectUpdate
	if !httptransport.ReadJSON(w, r, &input, "資料無效。") {
		return
	}
	update := projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: input.Title, Body: input.Body}, ExpectedVersion: input.ExpectedVersion}
	if input.Settings != nil {
		settings := projectDomainEntity.Settings{}
		for _, f := range input.Settings.Fields {
			settings.Fields = append(settings.Fields, projectDomainEntity.Field{ID: f.Id, Name: f.Name, Options: f.Options})
		}
		for _, v := range input.Settings.Views {
			settings.Views = append(settings.Views, projectDomainEntity.View{ID: v.Id, Name: v.Name, FieldID: v.FieldId})
		}
		update.Settings = &settings
	}
	if input.ItemProgress != nil {
		update.ItemID, update.ItemStatus = input.ItemProgress.ItemId, string(input.ItemProgress.Status)
	}
	if input.LinkRepositoryId != nil {
		update.LinkRepositoryID = *input.LinkRepositoryId
	}
	if input.UnlinkRepositoryId != nil {
		update.UnlinkRepositoryID = *input.UnlinkRepositoryId
	}
	i, e := s.service.Update(r.Context(), authentication.UserID(r.Context()), ownerType, ownerID, id, update)
	if !writeError(w, e) {
		s.writeProject(w, r, ownerType, ownerID, i)
	}
}

func (s *projectServer) ListOwnerProjectItems(w http.ResponseWriter, r *http.Request, ownerType, ownerID, id string, p publicapi.ListOwnerProjectItemsParams) {
	cursor := ""
	if p.Cursor != nil {
		cursor = *p.Cursor
	}
	page, e := readForDelivery(r, func() (projectDomainEntity.ItemPage, error) {
		return s.service.ListItems(r.Context(), authentication.UserID(r.Context()), ownerType, ownerID, id, cursor)
	})
	if writeError(w, e) {
		return
	}
	items := make([]publicapi.ProjectItem, 0, len(page.Items))
	for _, i := range page.Items {
		items = append(items, publicapi.ProjectItem{Id: i.ID, IssueId: i.IssueID, Title: i.Title, State: publicapi.ProjectItemState(i.State)})
	}
	httptransport.WriteJSON(w, 200, publicapi.ProjectItemPage{Items: items, NextCursor: page.NextCursor})
}

func (s *projectServer) AddOwnerProjectItem(w http.ResponseWriter, r *http.Request, ownerType, ownerID, id string, _ publicapi.AddOwnerProjectItemParams) {
	var input publicapi.ProjectItemAddition
	if !httptransport.ReadJSON(w, r, &input, "資料無效。") {
		return
	}
	i, e := s.service.ChangeItem(r.Context(), authentication.UserID(r.Context()), ownerType, ownerID, id, input.IssueId, true, input.ExpectedVersion)
	if !writeError(w, e) {
		s.writeProject(w, r, ownerType, ownerID, i)
	}
}

func (s *projectServer) RemoveOwnerProjectItem(w http.ResponseWriter, r *http.Request, ownerType, ownerID, id, itemID string, p publicapi.RemoveOwnerProjectItemParams) {
	i, e := s.service.ChangeItem(r.Context(), authentication.UserID(r.Context()), ownerType, ownerID, id, itemID, false, p.ExpectedVersion)
	if !writeError(w, e) {
		s.writeProject(w, r, ownerType, ownerID, i)
	}
}

func (s *projectServer) CreateOwnerProject(w http.ResponseWriter, r *http.Request, ownerType, ownerID string, p publicapi.CreateOwnerProjectParams) {
	var input publicapi.OwnerProjectCreation
	if !httptransport.ReadJSON(w, r, &input, "資料無效。") {
		return
	}
	source := ""
	if input.DefaultRepositoryId != nil {
		source = *input.DefaultRepositoryId
		if !projectDomainEntity.ValidID(source) {
			writeError(w, projectDomainEntity.ErrInput)
			return
		}
	}
	content := projectDomainEntity.Content{Title: input.Title, Body: input.Body, SourceRepositoryID: source}
	if input.CopyFrom != nil {
		content.CopyOwnerType, content.CopyOwnerID, content.CopyProjectID = input.CopyFrom.OwnerType, input.CopyFrom.OwnerId, input.CopyFrom.ProjectId
	}
	value, e := s.service.Create(r.Context(), authentication.UserID(r.Context()), ownerType, ownerID, p.IdempotencyKey, content)
	if !writeError(w, e) {
		s.writeProject(w, r, ownerType, ownerID, value)
	}
}
