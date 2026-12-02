package dto

import (
	teamentity "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/entity"
)

type Page struct {
	Items      []teamentity.Group
	NextCursor string
}
