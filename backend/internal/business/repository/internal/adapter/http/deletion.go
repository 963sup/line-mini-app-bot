package repositoryhttp

import (
	"context"
	"net/http"
	"time"

	entity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func (s *repositoryServer) DeleteRepository(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	var input publicapi.RepositoryDeleteRequest
	s.writeGovernance(w, r, &input, func(ctx context.Context, actor string) error {
		return s.service.Governance.DeleteRepository(ctx, actor, id, input.FullName, input.ExpectedVersion)
	})
}

func (s *repositoryServer) RestoreRepository(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	var input publicapi.RepositoryRestoreRequest
	s.writeGovernance(w, r, &input, func(ctx context.Context, actor string) error {
		_, err := s.service.Governance.RestoreRepository(ctx, actor, id, input.Slug, input.ExpectedVersion)
		return err
	})
}

func (s *repositoryServer) ListDeletedRepositories(w http.ResponseWriter, r *http.Request, ownerType publicapi.ListDeletedRepositoriesParamsOwnerType, ownerId string, params publicapi.ListDeletedRepositoriesParams) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, entity.ErrUnavailable)
		return
	}
	if len(r.URL.Query()["cursor"]) > 1 {
		writeError(w, entity.ErrCursor)
		return
	}
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	writeProtectedRead(w, r, s.auth, actor, func() (publicapi.DeletedRepositoryPage, error) {
		page, err := s.service.Governance.ListDeletedRepositories(ctx, actor, entity.OwnerType(ownerType), ownerId, cursor)
		if err != nil {
			return publicapi.DeletedRepositoryPage{}, err
		}
		out := publicapi.DeletedRepositoryPage{Items: make([]publicapi.DeletedRepository, 0, len(page.Items))}
		for _, item := range page.Items {
			out.Items = append(out.Items, publicapi.DeletedRepository{Id: item.ID, Name: item.Name, Slug: item.Slug, Version: item.Version, DeletedAt: item.DeletedAt, RestoreUntil: item.RestoreUntil})
		}
		if page.NextCursor != "" {
			out.NextCursor = &page.NextCursor
		}
		return out, nil
	})
}
