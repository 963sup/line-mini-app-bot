package issuehttp

import (
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func commentView(c issue.Comment) publicapi.IssueComment {
	return publicapi.IssueComment{Id: c.ID, RepositoryId: c.RepositoryID, IssueId: c.IssueID, Body: c.Body, Author: (*publicapi.PublicAttribution)(c.Author), Version: c.Version, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

func (s *issueServer) ListIssueComments(w http.ResponseWriter, r *http.Request, repositoryID string, id string, params publicapi.ListIssueCommentsParams) {
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	page, err := s.service.ListComments(r.Context(), authentication.UserID(r.Context()), repositoryID, id, cursor)
	if writeError(w, err) {
		return
	}
	items := make([]publicapi.IssueComment, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, commentView(item))
	}
	httptransport.WriteJSON(w, 200, publicapi.IssueCommentPage{Items: items, NextCursor: page.NextCursor})
}

func (s *issueServer) CreateIssueComment(w http.ResponseWriter, r *http.Request, repositoryID string, id string, params publicapi.CreateIssueCommentParams) {
	var input publicapi.IssueCommentCreation
	if !httptransport.ReadJSON(w, r, &input, "問題留言無效。") {
		return
	}
	item, err := s.service.CreateComment(r.Context(), authentication.UserID(r.Context()), repositoryID, id, params.IdempotencyKey, input.Body)
	if !writeError(w, err) {
		httptransport.WriteJSON(w, 200, commentView(item))
	}
}
