// Package application decides access using current facts supplied by resource owners.
package application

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

type RepositoryAction uint8

const (
	Read RepositoryAction = iota + 1
	Contribute
	Manage
)

// OrganizationFacts reads current qualification in the caller's read or write transaction.
type OrganizationFacts struct {
	Member func(organizationID, actor string) (bool, error)
	Owner  func(organizationID string) (string, error)
}

var ErrFactsUnavailable = errors.New("authorization facts unavailable")

// Allows decides access to an active repository from its typed ownership and
// the qualification required by the action.
func (scope OwnerScope) Allows(actor string, action RepositoryAction, facts OrganizationFacts) (bool, error) {
	switch action {
	case Read, Contribute:
		return scope.Participates(actor, facts.Member)
	case Manage:
		if actor == "" || scope.OwnerID == "" {
			return false, nil
		}
		switch scope.Type {
		case Personal:
			return scope.Participates(actor, nil)
		case Organization:
			if facts.Owner == nil {
				return false, ErrFactsUnavailable
			}
			owner, err := facts.Owner(scope.OwnerID)
			return err == nil && owner == actor, err
		}
	}
	return false, nil
}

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
