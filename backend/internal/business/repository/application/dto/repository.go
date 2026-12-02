package dto

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type Page struct {
	Items      []repositoryentity.Repository
	NextCursor string
}

// ContentScope is the repository identity and owner observed by an authorized
// reader. Content writes recheck the owner and actor in their own transaction.
type ContentScope struct {
	ID, OwnerID string
	ViewerRole  auth.RepositoryRole
}
