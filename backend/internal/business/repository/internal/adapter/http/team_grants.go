package repositoryhttp

import (
	"context"
	"mime"
	"net/http"
	"time"

	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	repository "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func (s *repositoryServer) SetRepositoryTeamGrant(w http.ResponseWriter, r *http.Request, id, teamID string, _ publicapi.SetRepositoryTeamGrantParams) {
	s.changeTeamGrant(w, r, id, teamID, false)
}

func (s *repositoryServer) RemoveRepositoryTeamGrant(w http.ResponseWriter, r *http.Request, id, teamID string, _ publicapi.RemoveRepositoryTeamGrantParams) {
	s.changeTeamGrant(w, r, id, teamID, true)
}

func (s *repositoryServer) changeTeamGrant(w http.ResponseWriter, r *http.Request, id, teamID string, remove bool) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, repository.ErrUnavailable)
		return
	}
	if len(r.Header.Values("Idempotency-Key")) != 1 {
		writeError(w, repository.ErrInput)
		return
	}
	var role auth.RepositoryRole
	if !remove {
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var input publicapi.RepositoryTeamGrantChange
		if !httptransport.ReadJSON(w, r, &input, "團隊授權內容無效。") {
			return
		}
		role = auth.RepositoryRole(input.Role)
		if !role.Valid() {
			writeError(w, repository.ErrInput)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	change := repository.TeamGrantChange{RepositoryID: id, Actor: actor, TeamID: teamID, RequestID: r.Header.Get("Idempotency-Key"), Role: role}
	if !writeError(w, s.service.Governance.ChangeTeamGrant(ctx, change)) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *repositoryServer) ListTeamRepositories(w http.ResponseWriter, r *http.Request, teamID string, params publicapi.ListTeamRepositoriesParams) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, repository.ErrUnavailable)
		return
	}
	var cursor string
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	page, err := s.service.Governance.TeamRepositories(ctx, actor, teamID, cursor)
	if writeError(w, err) {
		return
	}
	items := make([]publicapi.TeamRepositoryAccess, 0, len(page.Items))
	for _, item := range page.Items {
		sources := make([]publicapi.RepositoryTeamGrantSource, 0, len(item.Sources))
		for _, source := range item.Sources {
			sources = append(sources, publicapi.RepositoryTeamGrantSource{
				TeamId: source.TeamID, Role: publicapi.RepositoryTeamGrantSourceRole(source.Role), Inherited: source.TeamID != teamID,
			})
		}
		items = append(items, publicapi.TeamRepositoryAccess{Id: item.ID, Name: item.Name, Sources: sources, CanRemove: item.CanRemove})
	}
	httptransport.WriteJSON(w, http.StatusOK, publicapi.TeamRepositoriesPage{Items: items, NextCursor: page.NextCursor})
}

func (s *repositoryServer) ListRepositoryTeamGrantOptions(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Governance == nil {
		writeError(w, repository.ErrUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	rows, err := s.service.Governance.TeamGrantOptions(ctx, actor, id)
	if writeError(w, err) {
		return
	}
	options := make([]publicapi.RepositoryTeamGrantOption, 0, len(rows))
	for _, row := range rows {
		option := publicapi.RepositoryTeamGrantOption{TeamId: row.TeamID, Name: row.Name}
		if row.Role != "" {
			role := publicapi.RepositoryTeamGrantOptionRole(row.Role)
			option.Role = &role
		}
		options = append(options, option)
	}
	httptransport.WriteJSON(w, http.StatusOK, publicapi.RepositoryTeamGrantOptions{Items: options})
}
