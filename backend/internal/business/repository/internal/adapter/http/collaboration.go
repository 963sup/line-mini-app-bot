package repositoryhttp

import (
	"context"
	"net/http"
	"time"

	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	repository "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func (s *repositoryServer) ListRepositoryCollaborations(w http.ResponseWriter, r *http.Request, id string, params publicapi.ListRepositoryCollaborationsParams) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if s.service == nil || s.service.Collaborations == nil {
		writeError(w, repository.ErrUnavailable)
		return
	}
	if len(r.URL.Query()["cursor"]) > 1 {
		writeError(w, repository.ErrCursor)
		return
	}
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	result, err := s.service.Collaborations.ListCollaborations(ctx, id, actor, cursor)
	if writeError(w, err) {
		return
	}
	items := make([]publicapi.RepositoryCollaboration, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, publicapi.RepositoryCollaboration{UserId: item.UserID, Role: publicapi.RepositoryCollaborationRole(item.Role), Version: item.Version})
	}
	httptransport.WriteJSON(w, http.StatusOK, publicapi.RepositoryCollaborationPage{Items: items, NextCursor: result.NextCursor})
}

func (s *repositoryServer) GrantRepositoryCollaboration(w http.ResponseWriter, r *http.Request, id string) {
	var input publicapi.RepositoryCollaborationGrant
	s.writeCollaboration(w, r, id, &input, func() repository.CollaborationChange {
		return repository.CollaborationChange{
			Action: repository.GrantCollaboration, Target: input.UserId,
			Role: auth.RepositoryRole(input.Role), RequestID: input.RequestId,
		}
	})
}

func (s *repositoryServer) ChangeRepositoryCollaborationRole(w http.ResponseWriter, r *http.Request, id, userID string) {
	var input publicapi.RepositoryCollaborationRoleChange
	s.writeCollaboration(w, r, id, &input, func() repository.CollaborationChange {
		return repository.CollaborationChange{
			Action: repository.ChangeCollaboration, Target: userID, Role: auth.RepositoryRole(input.Role),
			RequestID: input.RequestId, ExpectedVersion: input.ExpectedVersion,
		}
	})
}

func (s *repositoryServer) RevokeRepositoryCollaboration(w http.ResponseWriter, r *http.Request, id, userID string) {
	var input publicapi.RepositoryCollaborationRevocation
	s.writeCollaboration(w, r, id, &input, func() repository.CollaborationChange {
		return repository.CollaborationChange{
			Action: repository.RevokeCollaboration, Target: userID,
			RequestID: input.RequestId, ExpectedVersion: input.ExpectedVersion,
		}
	})
}

func (s *repositoryServer) writeCollaboration(w http.ResponseWriter, r *http.Request, id string, input any, command func() repository.CollaborationChange) {
	w.Header().Set("Cache-Control", "no-store")
	s.writeGovernance(w, r, input, func(ctx context.Context, actor string) error {
		if s.service.Collaborations == nil {
			return repository.ErrUnavailable
		}
		return s.service.Collaborations.ChangeCollaboration(ctx, id, actor, command())
	})
}
