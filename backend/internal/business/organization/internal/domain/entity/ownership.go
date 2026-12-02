package entity

import "github.com/963sup/line-mini-app-bot/internal/business/organization"

// TransferOwnership determines the new owner from the current ownership and
// membership facts. The caller must load and save them in one transaction.
func (o Organization) TransferOwnership(actor, successor string, successorIsMember bool) (Organization, error) {
	if actor == "" || o.OwnerUserID != actor {
		return Organization{}, organization.ErrNotFound
	}
	if successor == "" || (successor != actor && !successorIsMember) {
		return Organization{}, organization.ErrInvalid
	}
	o.OwnerUserID = successor
	return o, nil
}
