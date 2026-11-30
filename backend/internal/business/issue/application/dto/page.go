package dto

import (
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/domain/entity"
)

type Page struct {
	Items      []issueentity.Issue
	NextCursor string
}
type Filter struct{ Cursor, State, Query string }

type StateCounts struct{ Open, InProgress, Completed int64 }
