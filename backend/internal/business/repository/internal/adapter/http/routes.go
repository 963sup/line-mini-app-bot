package repositoryhttp

import (
	authroles "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"github.com/963sup/line-mini-app-bot/internal/platform/writeoutcome"
)

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"reflect"
	"strconv"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}

func view(r repositoryentity.Repository) publicapi.Repository {
	labels, discussions := r.ViewerPermissions.Allows(authroles.ManageLabels), r.ViewerPermissions.Allows(authroles.ParticipateInDiscussions)
	address, binding := r.ViewerPermissions.Allows(authroles.MaintainRepository), r.ViewerPermissions.Allows(authroles.ManageRepositoryAccess)
	triage, milestones := r.ViewerPermissions.Allows(authroles.TriageIssues), r.ViewerPermissions.Allows(authroles.ManageMilestones)
	writeContent := r.ViewerPermissions.Allows(authroles.WriteRepositoryContent)
	response := publicapi.Repository{CanWriteContent: &writeContent, CanManageLabels: &labels, CanParticipateInDiscussions: &discussions, CanEditAddress: &address, CanManageBinding: &binding, CanTriageIssues: &triage, CanManageMilestones: &milestones, Id: r.ID, OwnerType: publicapi.RepositoryOwnerType(r.OwnerType), OwnerId: r.OwnerID, Name: r.Name, Slug: r.Slug, Status: publicapi.RepositoryStatus(r.Status), Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	canArchive := r.ViewerPermissions.Allows(authroles.ChangeRepositoryArchive)
	response.CanChangeArchive = &canArchive
	response.CanDelete = &r.ViewerCanDelete
	if r.ArchiveReason != "" {
		response.ArchiveReason = &r.ArchiveReason
	}
	if r.Address != nil {
		response.Address = &publicapi.RepositoryAddress{CountryCode: r.Address.CountryCode, PostalCode: r.Address.PostalCode, AddressLine: r.Address.AddressLine}
	}
	if r.InteractionGroupID != "" {
		response.GroupId = &r.InteractionGroupID
	}
	return response
}

func (s *repositoryServer) UpdateRepositoryAddress(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	user, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "空間尚未啟用。")
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		httptransport.WriteRequestError(w, 415, "invalid_content_type", "請使用 JSON。", false)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var input publicapi.RepositoryAddressUpdate
	if !httptransport.ReadJSON(w, r, &input, "地址內容無效。") {
		return
	}
	address, err := repositoryentity.NewAddress(input.Address.CountryCode, input.Address.PostalCode, input.Address.AddressLine)
	if err != nil || !repositoryentity.ValidID(id) {
		httptransport.WriteRequestError(w, 400, "invalid_input", "地址內容無效。", false)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	_, err = s.service.UpdateAddress(ctx, user, id, input.ExpectedVersion, address, time.Now().UTC())
	if writeError(w, err) {
		return
	}
	s.deliverRepository(w, r, ctx, user, id)
}

func (s *repositoryServer) RenameRepository(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, repositoryentity.ErrUnavailable)
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		httptransport.WriteRequestError(w, 415, "invalid_content_type", "請使用 JSON。", false)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var input publicapi.RepositoryNameUpdate
	if !httptransport.ReadJSON(w, r, &input, "名稱內容無效。") {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	_, err = s.service.Governance.RenameRepository(ctx, actor, id, input.Name, input.Slug, input.ExpectedVersion)
	if !writeError(w, err) {
		s.deliverRepository(w, r, ctx, actor, id)
	}
}

func (s *repositoryServer) SetRepositoryArchive(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, repositoryentity.ErrUnavailable)
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		httptransport.WriteRequestError(w, 415, "invalid_content_type", "請使用 JSON。", false)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var input publicapi.RepositoryArchiveChange
	if !httptransport.ReadJSON(w, r, &input, "封存內容無效。") {
		return
	}
	if input.Archived == nil {
		writeError(w, repositoryentity.ErrInput)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	_, err = s.service.Governance.SetArchive(ctx, actor, id, repositoryentity.ArchiveChange{Archived: *input.Archived, FullName: input.FullName, Reason: input.Reason, Version: input.ExpectedVersion})
	if !writeError(w, err) {
		s.deliverRepository(w, r, ctx, actor, id)
	}
}

type repositoryServer struct {
	service *repoapp.Service
	auth    Authenticator
}

var _ httpapi.RepositoryServer = (*repositoryServer)(nil)

func Register(mux *http.ServeMux, service *repoapp.Service, auth Authenticator) {
	httpapi.RegisterRepositories(mux, &repositoryServer{service: service, auth: auth})
}

func (s *repositoryServer) ListRepositories(w http.ResponseWriter, r *http.Request, params publicapi.ListRepositoriesParams) {
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	s.read(w, r, "", cursor, params.OwnerId, false)
}

func (s *repositoryServer) GetRepository(w http.ResponseWriter, r *http.Request, id string) {
	s.read(w, r, id, "", nil, true)
}

func (s *repositoryServer) GetRepositoryOverview(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := httptransport.AuthenticatePublicRead(s.auth, w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, repositoryentity.ErrUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	repository, err := s.service.Governance.GetOverview(ctx, actor, id)
	if !writeError(w, err) {
		guarded := httptransport.GuardReadDelivery(w, actor, func() (string, string, bool) { return httptransport.AuthenticatePublicRead(s.auth, w, r) }, func() (bool, error) {
			current, e := s.service.Governance.GetOverview(ctx, actor, id)
			if errors.Is(e, repositoryentity.ErrNotFound) {
				return false, nil
			}
			return current.ID == repository.ID && current.Slug == repository.Slug && current.Name == repository.Name, e
		})
		httptransport.WriteJSON(guarded, http.StatusOK, publicapi.RepositoryOverview{Id: repository.ID, Name: repository.Name, Slug: repository.Slug})
	}
}

func (s *repositoryServer) ResolveRepository(w http.ResponseWriter, r *http.Request, ownerType publicapi.ResolveRepositoryParamsOwnerType, ownerKey publicapi.OwnerId, slug publicapi.RepositorySlug) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, repositoryentity.ErrUnavailable)
		return
	}
	kind := repositoryOwnerPathType(string(ownerType))
	if kind == "" {
		writeError(w, repositoryentity.ErrNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	writeProtectedRead(w, r, s.auth, actor, func() (publicapi.Repository, error) {
		repository, err := s.service.Governance.ResolveRepository(ctx, actor, kind, ownerKey, slug)
		return view(repository), err
	})
}

func repositoryOwnerPathType(ownerType string) repositoryentity.OwnerType {
	switch ownerType {
	case "user":
		return repositoryentity.OwnerUser
	case "organization":
		return repositoryentity.OwnerOrganization
	default:
		return ""
	}
}

func (s *repositoryServer) ResolveRepositoryResource(w http.ResponseWriter, r *http.Request, ownerType string, ownerKey publicapi.OwnerId, slug publicapi.RepositorySlug, kind string, number string) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := httptransport.AuthenticatePublicRead(s.auth, w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, repositoryentity.ErrUnavailable)
		return
	}
	owner := repositoryOwnerPathType(ownerType)
	var ownerPrefix, resourceKind string
	switch owner {
	case repositoryentity.OwnerUser:
		ownerPrefix = "/u/"
	case repositoryentity.OwnerOrganization:
		ownerPrefix = "/o/"
	}
	switch kind {
	case "issues":
		resourceKind = "issue"
	case "discussions":
		resourceKind = "discussion"
	}
	n, err := strconv.ParseInt(number, 10, 64)
	if ownerPrefix == "" || resourceKind == "" || err != nil || strconv.FormatInt(n, 10) != number {
		writeError(w, repositoryentity.ErrNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	ref, err := s.service.Governance.ResolveResourceLocation(ctx, actor, owner, ownerKey, slug, resourceKind, n)
	if !writeError(w, err) {
		guarded := httptransport.GuardReadDelivery(w, actor, func() (string, string, bool) { return httptransport.AuthenticatePublicRead(s.auth, w, r) }, func() (bool, error) {
			current, e := s.service.Governance.ResolveResourceLocation(ctx, actor, owner, ownerKey, slug, resourceKind, n)
			if errors.Is(e, repositoryentity.ErrNotFound) {
				return false, nil
			}
			return current == ref, e
		})
		httptransport.WriteJSON(guarded, 200, publicapi.ResolvedRepositoryResource{
			RepositoryId: ref.RepositoryID,
			Id:           ref.ResourceID,
			CanonicalUrl: ownerPrefix + ownerKey + "/" + ref.Slug + "/" + kind + "/" + number,
		})
	}
}

func (s *repositoryServer) read(w http.ResponseWriter, r *http.Request, id, cursor string, owner *string, detail bool) {
	service, auth := s.service, s.auth

	w.Header().Set("Cache-Control", "no-store")
	user, _, ok := auth.Authenticate(w, r)
	if !ok {
		return
	}
	if service == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "空間尚未啟用。")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if detail {

		if !repositoryentity.ValidID(id) {
			writeError(w, repositoryentity.ErrNotFound)
			return
		}
		s.deliverRepository(w, r, ctx, user, id)
		return
	}
	values := r.URL.Query()["cursor"]
	if len(values) > 1 || len(cursor) > 1024 {
		writeError(w, repositoryentity.ErrCursor)
		return
	}
	ownerID := ""
	if owner != nil {
		if len(r.URL.Query()["ownerId"]) != 1 || !repositoryentity.ValidOwnerID(*owner) {
			httptransport.WriteAPIError(w, 400, "invalid_input", "來源擁有者格式無效。")
			return
		}
		ownerID = *owner
	}
	writeProtectedRead(w, r, auth, user, func() (publicapi.RepositoryPage, error) {
		page, err := service.List(ctx, user, cursor, ownerID)
		if err != nil {
			return publicapi.RepositoryPage{}, err
		}
		items := make([]publicapi.Repository, 0, len(page.Items))
		for _, item := range page.Items {
			items = append(items, view(item))
		}
		return publicapi.RepositoryPage{Items: items, NextCursor: page.NextCursor}, nil
	})
}

func (s *repositoryServer) deliverRepository(w http.ResponseWriter, r *http.Request, ctx context.Context, actor, id string) {
	writeProtectedRead(w, r, s.auth, actor, func() (publicapi.Repository, error) {
		value, err := s.service.Get(ctx, actor, id)
		if r.Method != http.MethodGet {
			return writeoutcome.AfterCommit(view(value), err)
		}
		return view(value), err
	})
}

func writeProtectedRead[T any](w http.ResponseWriter, r *http.Request, auth Authenticator, actor string, read func() (T, error)) {
	value, err := read()
	if writeError(w, err) {
		return
	}
	guarded := httptransport.GuardReadDelivery(w, actor, func() (string, string, bool) { return auth.Authenticate(w, r) }, func() (bool, error) {
		current, err := read()
		if errors.Is(err, repositoryentity.ErrNotFound) {
			return false, nil
		}
		return reflect.DeepEqual(value, current), err
	})
	httptransport.WriteJSON(guarded, http.StatusOK, value)
}

func writeError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, repositoryentity.ErrNotFound):
		httptransport.WriteResourceError(w, 404, "not_found", "找不到此空間。", err, false)
	case errors.Is(err, repositoryentity.ErrCursor):
		httptransport.WriteServiceError(w, 400, "invalid_cursor", "分頁已失效，請重新查詢。", err)
	case errors.Is(err, repositoryentity.ErrInput):
		httptransport.WriteResourceError(w, 400, "invalid_input", "儲存庫操作內容無效。", err, false)
	case errors.Is(err, repositoryentity.ErrInvitationRequired):
		httptransport.WriteServiceError(w, 409, "invitation_required", "請使用具名邀請，待對方接受後開通庫權。", err)
	case errors.Is(err, repositoryentity.ErrSlugTaken):
		httptransport.WriteResourceError(w, 409, "repository_slug_taken", "此擁有者已使用這個網址名稱。", err, false)
	case errors.Is(err, repositoryentity.ErrConflict):
		httptransport.WriteResourceError(w, 409, "conflict", "空間資料已更新，請重新載入。", err, false)
	default:
		httptransport.WriteServiceError(w, 503, "unavailable", "暫時無法讀取空間，請重試。", err)
	}
	return true
}

func (s *repositoryServer) writeGovernance(w http.ResponseWriter, r *http.Request, input any, apply func(context.Context, string) error) {
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, repositoryentity.ErrUnavailable)
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		httptransport.WriteRequestError(w, 415, "invalid_content_type", "請使用 JSON。", false)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if !httptransport.ReadJSON(w, r, input, "儲存庫操作內容無效。") {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if writeError(w, apply(ctx, actor)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *repositoryServer) CreateRepository(w http.ResponseWriter, r *http.Request, id string) {
	var input publicapi.CreateRepositoryJSONBody
	s.writeGovernance(w, r, &input, func(ctx context.Context, actor string) error {
		return s.service.Governance.CreateRepository(ctx, actor, id, input.Name, repositoryentity.OwnerType(input.OwnerType), input.OwnerId, input.Slug)
	})
}

func (s *repositoryServer) SetRepositoryLineBinding(w http.ResponseWriter, r *http.Request, id string) {
	var input publicapi.SetRepositoryLineBindingJSONBody
	s.writeGovernance(w, r, &input, func(ctx context.Context, actor string) error {
		if input.Action != "link" && input.Action != "unlink" {
			return repositoryentity.ErrInput
		}
		return s.service.ChangeLineBinding(ctx, actor, id, input.GroupId, input.RequestId.String(), input.Action == "link")
	})
}

func (s *repositoryServer) GetRepositoryLineBinding(w http.ResponseWriter, r *http.Request, id string) {
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, repositoryentity.ErrUnavailable)
		return
	}
	group, err := s.service.Governance.GetLineBinding(r.Context(), actor, id)
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 200, map[string]any{"groupId": group})
	}
}

func (s *repositoryServer) GetGroupRepository(w http.ResponseWriter, r *http.Request, groupID string) {
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if !lineid.ValidGroup(groupID) {
		writeError(w, repositoryentity.ErrInput)
		return
	}
	if s.service == nil || s.service.Governance == nil || s.service.VerifyGroupMember == nil {
		writeError(w, repositoryentity.ErrUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	member, err := s.service.VerifyGroupMember(ctx, groupID, actor)
	if writeError(w, err) {
		return
	}
	if !member {
		writeError(w, repositoryentity.ErrNotFound)
		return
	}
	id, err := s.service.Governance.GroupRepository(ctx, actor, groupID)
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 200, map[string]string{"repositoryId": id})
	}
}
