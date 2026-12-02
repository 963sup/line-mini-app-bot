package dto

import repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"

type Page struct {
	Items      []repositoryentity.Repository
	NextCursor string
}
