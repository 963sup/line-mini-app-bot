// Package journal defines journal operations and values passed to callers.
package journal

import (
	"errors"
	"time"
)

var (
	ErrUnavailable = errors.New("journal dependency unavailable")
	ErrInput       = errors.New("invalid journal")
	ErrNotFound    = errors.New("journal or source unavailable to actor")
	ErrConflict    = errors.New("idempotency key already used for different content")
)

type (
	Reference struct{ Kind, ID string }
	Work      struct {
		Name       string
		Percent    int
		Reference  *Reference
		ObjectID   string
		SpaceIDs   []string
		ObjectName string
		SpaceNames []string
	}
)

type (
	Personnel struct{ Management, Control, Workers []string }
	Draft     struct {
		GroupID         string
		RepositoryID    string
		WorkDate        time.Time
		Personnel       Personnel
		Today, Tomorrow []Work
	}
)

type Entry struct {
	Draft
	ID, CreatorID string
	CreatedAt     time.Time
}
