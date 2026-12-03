package repositoryhttp

import (
	"context"
	"mime"
	"net/http"
	"time"

	entity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func (s *repositoryServer) GetRepositoryVisibility(w http.ResponseWriter, r *http.Request, id string) {
	s.repositoryVisibility(w, r, id, false)
}

func (s *repositoryServer) UpdateRepositoryVisibility(w http.ResponseWriter, r *http.Request, id string) {
	s.repositoryVisibility(w, r, id, true)
}

func (s *repositoryServer) repositoryVisibility(w http.ResponseWriter, r *http.Request, id string, change bool) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, entity.ErrUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	var result entity.VisibilitySettings
	var err error
	if change {
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var input publicapi.RepositoryVisibilityUpdate
		if !httptransport.ReadJSON(w, r, &input, "可見性內容無效。") {
			return
		}
		if input.ExpectedEnterpriseAudienceRevision == nil || *input.ExpectedEnterpriseAudienceRevision < 0 {
			writeError(w, entity.ErrInput)
			return
		}
		result, err = s.service.Governance.ChangeVisibility(ctx, actor, id, entity.Visibility(input.Visibility), input.ExpectedVersion, *input.ExpectedEnterpriseAudienceRevision)
		if writeError(w, err) {
			return
		}
	} else {
		result, err = s.service.Governance.VisibilitySettings(ctx, actor, id)
		if writeError(w, err) {
			return
		}
	}
	httptransport.WriteJSON(w, http.StatusOK, publicapi.RepositoryVisibilitySettings{
		Visibility: publicapi.RepositoryVisibility(result.Visibility), Version: result.Version, EnterpriseAudienceRevision: result.EnterpriseAudienceRevision,
	})
}
