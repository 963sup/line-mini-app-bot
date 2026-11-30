package dto

import (
	journalentity "github.com/963sup/line-mini-app-bot/internal/business/journal/domain/entity"
)

type (
	Filter struct{ GroupID, RepositoryID, WorkDate, Cursor string }
	Page   struct {
		Items      []journalentity.Entry
		NextCursor string
	}
)
