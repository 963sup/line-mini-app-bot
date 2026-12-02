package space

import (
	spaceentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity/space"
)

type Page struct {
	Items      []spaceentity.Space
	NextCursor string
}
