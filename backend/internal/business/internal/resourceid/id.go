// Package resourceid defines the canonical format for repository-scoped resource IDs.
package resourceid

import "regexp"

var pattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Valid reports whether id is a canonical resource ID.
func Valid(id string) bool { return pattern.MatchString(id) }
