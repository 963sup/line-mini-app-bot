package dto

import discussionentity "github.com/963sup/line-mini-app-bot/internal/business/discussion/domain/entity"

type (
	Page struct {
		Items      []discussionentity.Discussion
		NextCursor string
	}
	CommentPage struct {
		Items      []discussionentity.Comment
		NextCursor string
	}
	Filter struct{ Cursor, Query string }
)
