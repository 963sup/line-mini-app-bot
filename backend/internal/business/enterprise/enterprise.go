// Package enterprise defines the enterprise facts shared by other modules.
package enterprise

import "errors"

// ErrProvisioningForbidden indicates the actor cannot open an enterprise.
var ErrProvisioningForbidden = errors.New("enterprise provisioning not permitted")

type Link struct {
	ID   string
	Name string
}

// Scope supplies display and lifecycle facts without exposing the enterprise document.
type Scope struct {
	PrivateProjectsOnly bool
	Name                string
	Disabled            bool
}

type OrganizationAffiliation struct {
	Attached bool
	Revision int64
}

type AffiliationChange struct {
	Attached         bool
	ExpectedRevision int64
}
