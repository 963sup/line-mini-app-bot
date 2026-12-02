package application

import auth "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"

// RepositoryRoleFor resolves ownership and explicit collaboration independently.
// Organization membership by itself is not a repository grant.
func (scope OwnerScope) RepositoryRoleFor(actor, organizationOwner string, collaboration auth.RepositoryRole) auth.RepositoryRole {
	if actor == "" || scope.OwnerID == "" {
		return ""
	}
	switch scope.Type {
	case Personal:
		if actor == scope.OwnerID {
			return auth.RoleAdmin
		}
		if collaboration == auth.RoleWrite {
			return auth.RoleWrite
		}
	case Organization:
		if actor == organizationOwner {
			return auth.RoleAdmin
		}
		if collaboration.Valid() {
			return collaboration
		}
	}
	return ""
}
