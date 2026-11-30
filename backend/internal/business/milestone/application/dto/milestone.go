package dto

import (
	milestonedomain "github.com/963sup/line-mini-app-bot/internal/business/milestone/domain"
)

type Page struct {
	Items      []milestonedomain.Milestone
	NextCursor string
}
