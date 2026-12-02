package dto

import (
	"time"

	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/entity"
)

type Page struct {
	Items      []objectentity.Object
	NextCursor string
}

type QuantityChange struct {
	ObjectID, Name, Actor, BeforeQuantity, BeforeUnit, AfterQuantity, AfterUnit string
	Version                                                                     int64
	At                                                                          time.Time
}

type QuantityChangePage struct {
	Items      []QuantityChange
	NextCursor string
}
