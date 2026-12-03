package entity

import "slices"

import "github.com/963sup/line-mini-app-bot/internal/business/organization"

type Organization struct {
	Name         string
	ID           string
	EnterpriseID string

	Disabled bool
}

// CheckAffiliationOwner validates both reads and changes of the enterprise relation.
func (o Organization) CheckAffiliationOwner(actor string, owners []string, enterpriseID string) error {
	if o.Disabled || actor == "" || !slices.Contains(owners, actor) {
		return organization.ErrNotFound
	}
	if enterpriseID == "" {
		return organization.ErrInvalid
	}
	if o.EnterpriseID != "" && o.EnterpriseID != enterpriseID {
		return organization.ErrConflict
	}
	return nil
}
