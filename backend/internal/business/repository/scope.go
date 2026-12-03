// Package repository defines the business contracts for access to a work repository.
package repository

import (
	"context"
	"errors"
	"regexp"

	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
)

var (
	ErrNotFound = errors.New("repository not found")
	ErrCursor   = errors.New("invalid repository cursor")
)

var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ValidResourceID checks the canonical ID format for a repository or a repository resource.
func ValidResourceID(id string) bool { return idPattern.MatchString(id) }

// ValidOwnerID checks the account and organization ID formats supported by a repository.
func ValidOwnerID(id string) bool { return identity.ValidUserID(id) || organization.ValidID(id) }

// ContentScope describes access observed when resolving a repository for an actor.
// Each content writer must check the actor and repository owner in its transaction.
type ContentScope struct {
	ID, OwnerID       string
	OrganizationOwned bool
	CanReadProtected  bool
	CanTriage         bool
}

// ContentScopeResolver adapts the configured repository lookup to a content reader's port.
type ContentScopeResolver func(context.Context, string, string) (ContentScope, error)

func (resolve ContentScopeResolver) ContentScope(ctx context.Context, actor, id string) (ContentScope, error) {
	return resolve(ctx, actor, id)
}

type DiscoveryItem struct{ ID, Name string }

type DiscoveryPage struct {
	Items      []DiscoveryItem
	NextCursor string
}

// IssueCounts describes the Issue projection read within a repository statistics transaction.
type IssueCounts struct{ Open, InProgress, Completed int64 }
