package projecthttp

import (
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/domain/entity"
)

import (
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"

	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated"
)

func inspectionView(v projectDomainEntity.InspectionSubmission) generated.InspectionSubmission {
	return generated.InspectionSubmission{Id: v.ID, Note: v.Note, SubmittedAt: v.SubmittedAt, SubmittedBy: v.SubmittedBy, SourceId: v.SourceID, SourceType: v.SourceType, SourceRepositoryId: v.SourceRepositoryID, SourceVersion: v.SourceVersion, Status: generated.InspectionSubmissionStatus(v.Status)}
}

func (s *projectServer) ListInspectionSubmissions(w http.ResponseWriter, r *http.Request, ownerType, sid, pid, item string) {
	entries, err := s.service.Inspections(r.Context(), authentication.UserID(r.Context()), ownerType, sid, pid, item, nil)
	if !writeError(w, err) {
		views := make([]generated.InspectionSubmission, 0, len(entries))
		for _, entry := range entries {
			views = append(views, inspectionView(entry))
		}
		httptransport.WriteJSON(w, http.StatusOK, views)
	}
}

func (s *projectServer) SubmitInspection(w http.ResponseWriter, r *http.Request, ownerType, sid, pid, item string, _ generated.SubmitInspectionParams) {
	var input generated.InspectionInput
	if !httptransport.ReadJSON(w, r, &input, "資料無效。") {
		return
	}
	entries, err := s.service.Inspections(r.Context(), authentication.UserID(r.Context()), ownerType, sid, pid, item, &input.Note)
	if !writeError(w, err) {
		httptransport.WriteJSON(w, http.StatusOK, inspectionView(entries[0]))
	}
}
