package dto

import (
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

type ItemPage struct {
	Items      []projectDomainEntity.Item
	NextCursor string
}
