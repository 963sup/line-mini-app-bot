package organizationid

import "regexp"

var organizationID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Valid checks the canonical document key. Membership is verified separately.
func Valid(id string) bool { return organizationID.MatchString(id) }
