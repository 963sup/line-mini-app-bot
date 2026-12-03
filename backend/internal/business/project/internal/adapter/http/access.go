package projecthttp

import (
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func (s *projectServer) ListProjectGrants(w http.ResponseWriter, r *http.Request, kind, owner, id string) {
	p, err := readForDelivery(r, func() (entity.Project, error) {
		return s.service.ManageAccess(r.Context(), authentication.UserID(r.Context()), kind, owner, id, nil)
	})
	if writeError(w, err) {
		return
	}
	result := publicapi.ProjectAccessSettings{BaseRole: publicapi.ProjectBaseRole(p.BaseRole), Visibility: publicapi.ProjectVisibility(p.Visibility), Version: p.Version, Grants: []publicapi.ProjectGrant{}}
	for _, g := range p.Grants {
		result.Grants = append(result.Grants, publicapi.ProjectGrant{SubjectType: publicapi.ProjectGrantSubjectType(g.SubjectType), SubjectId: g.SubjectID, Role: publicapi.ProjectRole(g.Role)})
	}
	httptransport.WriteJSON(w, http.StatusOK, result)
}

func (s *projectServer) SetProjectAccess(w http.ResponseWriter, r *http.Request, kind, owner, id string, _ publicapi.SetProjectAccessParams) {
	var input publicapi.ProjectAccessUpdate
	if !httptransport.ReadJSON(w, r, &input, "專案存取設定無效。") {
		return
	}
	s.changeAccess(w, r, kind, owner, id, entity.AccessChange{Visibility: string(input.Visibility), BaseRole: entity.Role(input.BaseRole), Version: input.ExpectedVersion})
}

func (s *projectServer) SetProjectGrant(w http.ResponseWriter, r *http.Request, kind, owner, id string, subjectType publicapi.ProjectGrantSubjectType, subjectID string, _ publicapi.SetProjectGrantParams) {
	var input publicapi.ProjectGrantAssignment
	if !httptransport.ReadJSON(w, r, &input, "專案角色無效。") {
		return
	}
	s.changeAccess(w, r, kind, owner, id, entity.AccessChange{SubjectType: string(subjectType), SubjectID: subjectID, Role: entity.Role(input.Role), Version: input.ExpectedVersion})
}

func (s *projectServer) RemoveProjectGrant(w http.ResponseWriter, r *http.Request, kind, owner, id string, subjectType publicapi.ProjectGrantSubjectType, subjectID string, params publicapi.RemoveProjectGrantParams) {
	s.changeAccess(w, r, kind, owner, id, entity.AccessChange{SubjectType: string(subjectType), SubjectID: subjectID, Version: params.ExpectedVersion})
}

func (s *projectServer) changeAccess(w http.ResponseWriter, r *http.Request, kind, owner, id string, change entity.AccessChange) {
	_, err := s.service.ManageAccess(r.Context(), authentication.UserID(r.Context()), kind, owner, id, &change)
	if !writeError(w, err) {
		w.WriteHeader(http.StatusNoContent)
	}
}
