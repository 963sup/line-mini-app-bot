// Package creationkey validates idempotency keys for resource creation.
package creationkey

import "regexp"

var pattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

// Valid reports whether key has the format accepted by creation commands.
func Valid(key string) bool { return pattern.MatchString(key) }
