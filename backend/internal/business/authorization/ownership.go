package authorization

import "errors"

type OwnerType string

const (
	Personal     OwnerType = "USER"
	Organization OwnerType = "ORGANIZATION"
)

// OwnerScope describes the validated ownership of an active resource.
type OwnerScope struct {
	Type    OwnerType
	OwnerID string
}

var ErrFactsUnavailable = errors.New("authorization facts unavailable")

// Participates resolves a personal owner or a current organization member.
// The caller supplies the lookup from the same snapshot as the operation.
func (scope OwnerScope) Participates(actor string, member func(organizationID, actor string) (bool, error)) (bool, error) {
	if actor == "" || scope.OwnerID == "" {
		return false, nil
	}
	switch scope.Type {
	case Personal:
		return scope.OwnerID == actor, nil
	case Organization:
		if member == nil {
			return false, ErrFactsUnavailable
		}
		allowed, err := member(scope.OwnerID, actor)
		return allowed && err == nil, err
	default:
		return false, nil
	}
}

// RepositoryRoleFor resolves ownership and explicit collaboration independently.
// Organization membership by itself is not a repository grant.
func (scope OwnerScope) RepositoryRoleFor(actor, organizationOwner string, collaboration RepositoryRole) RepositoryRole {
	if actor == "" || scope.OwnerID == "" {
		return ""
	}
	switch scope.Type {
	case Personal:
		if actor == scope.OwnerID {
			return RoleAdmin
		}
		if collaboration == RoleWrite {
			return RoleWrite
		}
	case Organization:
		if actor == organizationOwner {
			return RoleAdmin
		}
		if collaboration.Valid() {
			return collaboration
		}
	}
	return ""
}
