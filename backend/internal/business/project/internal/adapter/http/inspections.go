package projecthttp

import (
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

import (
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"

	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func inspectionView(v projectDomainEntity.InspectionSubmission) publicapi.InspectionSubmission {
	return publicapi.InspectionSubmission{Id: v.ID, Note: v.Note, SubmittedAt: v.SubmittedAt, SubmittedBy: v.SubmittedBy, SourceId: v.SourceID, SourceType: v.SourceType, SourceRepositoryId: v.SourceRepositoryID, SourceVersion: v.SourceVersion, Status: publicapi.InspectionSubmissionStatus(v.Status)}
}

func (s *projectServer) ListInspectionSubmissions(w http.ResponseWriter, r *http.Request, ownerType, sid, pid, item string) {
	entries, err := readForDelivery(r, func() ([]projectDomainEntity.InspectionSubmission, error) {
		return s.service.Inspections(r.Context(), authentication.UserID(r.Context()), ownerType, sid, pid, item, nil)
	})
	if !writeError(w, err) {
		views := make([]publicapi.InspectionSubmission, 0, len(entries))
		for _, entry := range entries {
			views = append(views, inspectionView(entry))
		}
		httptransport.WriteJSON(w, http.StatusOK, views)
	}
}

func (s *projectServer) SubmitInspection(w http.ResponseWriter, r *http.Request, ownerType, sid, pid, item string, _ publicapi.SubmitInspectionParams) {
	var input publicapi.InspectionInput
	if !httptransport.ReadJSON(w, r, &input, "資料無效。") {
		return
	}
	entries, err := s.service.Inspections(r.Context(), authentication.UserID(r.Context()), ownerType, sid, pid, item, &input.Note)
	if !writeError(w, err) {
		initial := inspectionView(entries[0])
		registerRead(r, initial, func() (publicapi.InspectionSubmission, error) {
			current, err := s.service.Inspections(r.Context(), authentication.UserID(r.Context()), ownerType, sid, pid, item, nil)
			for _, entry := range current {
				if entry.ID == entries[0].ID {
					return inspectionView(entry), err
				}
			}
			return publicapi.InspectionSubmission{}, err
		})
		httptransport.WriteJSON(w, http.StatusOK, initial)
	}
}
