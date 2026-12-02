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
