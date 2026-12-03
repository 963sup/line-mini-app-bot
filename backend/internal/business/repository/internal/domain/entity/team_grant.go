package entity

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
)

type TeamGrantChange struct {
	RepositoryID, Actor, TeamID, RequestID string
	Role                                   auth.RepositoryRole
}

func (c TeamGrantChange) Valid() bool {
	return ValidID(c.RepositoryID) && identity.ValidUserID(c.Actor) && auth.ValidUUID(c.TeamID) &&
		auth.ValidUUID(c.RequestID) && (c.Role == "" || c.Role.Valid())
}
