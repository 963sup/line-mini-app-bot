package repository

import (
	"github.com/963sup/line-mini-app-bot/internal/business/internal/number"

	"errors"
	"time"
)

// MaxResourceNumber is the largest integer represented exactly by browser clients.
const MaxResourceNumber = number.MaxSafeInteger

var ErrCreationConflict = errors.New("creation key already used for different content")

// NumberedCreation supplies a content owner's request to reserve a repository number.
// The content owner must authorize the operation and hash its normalized input.
type NumberedCreation struct {
	RepositoryID, OwnerID, ActorID            string
	ResourceType, IdempotencyKey, PayloadHash string
}

// NumberedResource identifies content independently of its domain state.
// Resource types share the repository's sequence and retain their opaque IDs.
type NumberedResource struct {
	RepositoryID, ResourceType, ResourceID string
	Number                                 int64
	CreatedAt                              time.Time
}
