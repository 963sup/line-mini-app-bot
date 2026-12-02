package entity

import "github.com/963sup/line-mini-app-bot/internal/business/organization"

type Organization struct {
	Name         string
	ID           string
	EnterpriseID string
	OwnerUserID  string
	Disabled     bool
}

// AttachForOwner receives the owner resolved from the resource's current authority.
func (o Organization) AttachForOwner(actor, owner, enterpriseID string) (Organization, error) {
	if o.Disabled || actor == "" || actor != owner {
		return o, organization.ErrNotFound
	}
	if enterpriseID == "" {
		return o, organization.ErrInvalid
	}
	if o.EnterpriseID != "" && o.EnterpriseID != enterpriseID {
		return o, organization.ErrConflict
	}
	o.EnterpriseID = enterpriseID
	return o, nil
}
