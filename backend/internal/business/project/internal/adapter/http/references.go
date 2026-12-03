package projecthttp

import (
	projectdto "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/dto"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

import (
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"

	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func referenceView(ref projectDomainEntity.Reference) publicapi.ProjectReference {
	out := publicapi.ProjectReference{Id: ref.ID, SourceType: publicapi.ProjectReferenceSourceType(ref.SourceType), SourceId: ref.SourceID, SourceRepositoryId: ref.SourceRepositoryID, SourceUnavailable: ref.SourceUnavailable, SourceTitle: ref.SourceTitle, SourceState: ref.SourceState}
	out.InspectionMode = "none"
	if ref.SupportsInspection() {
		out.InspectionMode = "history_only"
		if !ref.SourceUnavailable {
			out.InspectionMode = "submit_if_empty"
		}
	}
	status := publicapi.ProjectItemStatus(ref.ItemStatus)
	out.ItemStatus = &status
	if !ref.SourceUnavailable {
		if ref.Quantity != "" {
			out.Quantity = &ref.Quantity
		}
		if ref.Unit != "" {
			out.Unit = &ref.Unit
		}
		if ref.CompletedQuantity != "" {
			out.CompletedQuantity = &ref.CompletedQuantity
		}
		if ref.Type != "" {
			out.Type = &ref.Type
		}
	}
	return out
}

func (s *projectServer) ListProjectReferences(w http.ResponseWriter, r *http.Request, ownerType, sid, pid string, p publicapi.ListProjectReferencesParams) {
	cursor := ""
	if p.Cursor != nil {
		cursor = *p.Cursor
	}
	page, e := readForDelivery(r, func() (projectdto.ReferencePage, error) {
		return s.service.ListReferences(r.Context(), authentication.UserID(r.Context()), ownerType, sid, pid, cursor)
	})
	if writeError(w, e) {
		return
	}
	items := make([]publicapi.ProjectReference, 0, len(page.Items))
	for _, ref := range page.Items {
		items = append(items, referenceView(ref))
	}
	httptransport.WriteJSON(w, 200, publicapi.ProjectReferencePage{Items: items, NextCursor: page.NextCursor})
}

func (s *projectServer) AddProjectReference(w http.ResponseWriter, r *http.Request, ownerType, sid, pid string, _ publicapi.AddProjectReferenceParams) {
	var input publicapi.ProjectReferenceAddition
	if !httptransport.ReadJSON(w, r, &input, "資料無效。") {
		return
	}
	ref := projectDomainEntity.Reference{SourceType: string(input.SourceType), SourceID: input.SourceId}
	if input.SourceRepositoryId != nil {
		ref.SourceRepositoryID = *input.SourceRepositoryId
	}
	value, e := s.service.AddReference(r.Context(), authentication.UserID(r.Context()), ownerType, sid, pid, ref, input.ExpectedVersion)
	if !writeError(w, e) {
		s.writeProject(w, r, ownerType, sid, value)
	}
}

func (s *projectServer) RemoveProjectReference(w http.ResponseWriter, r *http.Request, ownerType, sid, pid, itemID string, p publicapi.RemoveProjectReferenceParams) {
	value, e := s.service.RemoveReference(r.Context(), authentication.UserID(r.Context()), ownerType, sid, pid, itemID, p.ExpectedVersion)
	if !writeError(w, e) {
		s.writeProject(w, r, ownerType, sid, value)
	}
}

func (s *projectServer) GetProjectReferenceState(w http.ResponseWriter, r *http.Request, ownerType, ownerID, pid string, p publicapi.GetProjectReferenceStateParams) {
	ref := projectDomainEntity.Reference{}
	if p.ItemId != nil {
		ref.ID = *p.ItemId
	}
	if p.SourceRepositoryId != nil {
		ref.SourceRepositoryID = *p.SourceRepositoryId
	}
	if p.SourceType != nil {
		ref.SourceType = string(*p.SourceType)
	}
	if p.SourceId != nil {
		ref.SourceID = *p.SourceId
	}
	value, err := readForDelivery(r, func() (publicapi.ProjectReferenceState, error) {
		present, matches, err := s.service.ReferenceState(r.Context(), authentication.UserID(r.Context()), ownerType, ownerID, pid, ref, p.DesiredPresent)
		return publicapi.ProjectReferenceState{Present: present, Matches: matches}, err
	})
	if !writeError(w, err) {
		httptransport.WriteJSON(w, http.StatusOK, value)
	}
}
