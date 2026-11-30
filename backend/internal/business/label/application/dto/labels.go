package dto

import (
	labelmodel "github.com/963sup/line-mini-app-bot/internal/business/label/domain"
)

type Page struct {
	Items      []labelmodel.Label
	NextCursor string
}
