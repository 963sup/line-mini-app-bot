package dto

import (
	milestonemodel "github.com/963sup/line-mini-app-bot/internal/business/milestone/domain"
)

type Page struct {
	Items      []milestonemodel.Milestone
	NextCursor string
}
