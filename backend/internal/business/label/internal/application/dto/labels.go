package dto

import (
	"github.com/963sup/line-mini-app-bot/internal/business/label"
)

type Page struct {
	Items      []label.Label
	NextCursor string
}
