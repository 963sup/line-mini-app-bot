// Package identity owns platform account identity.
package identity

import "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/domain"

// ValidUserID checks the canonical form of a platform account identifier.
// Account existence, activity and resource permissions require separate checks.
func ValidUserID(id string) bool { return domain.ValidUserID(id) }

// Attribution is the public account information allowed in a collaboration byline.
type Attribution = domain.Attribution
