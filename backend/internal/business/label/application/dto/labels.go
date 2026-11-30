package dto

import (
	labeldomain "github.com/963sup/line-mini-app-bot/internal/business/label/domain"
)

type Page struct {
	Items      []labeldomain.Label
	NextCursor string
}
