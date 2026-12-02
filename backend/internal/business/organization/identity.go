// Package organization defines the shared identifier and lifecycle facts.
package organization

import "regexp"

var organizationID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidID checks the canonical document key. Membership is verified separately.
func ValidID(id string) bool { return organizationID.MatchString(id) }
