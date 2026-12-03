package entity

import (
	"errors"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

var ErrNotFound = repository.ErrNotFound

var ErrUnavailable = errors.New("repository unavailable")

var ErrCursor = repository.ErrCursor

var ErrInput = errors.New("invalid repository input")

var ErrInvitationRequired = errors.New("named repository invitation required")

var ErrConflict = errors.New("repository version conflict")

var ErrSlugTaken = errors.New("repository slug already reserved")

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func ValidName(value string) bool {
	return value != "" && utf8.RuneCountInString(value) <= 120
}

func ValidSlug(value string) bool {
	return len(value) <= 63 && slugPattern.MatchString(value)
}

type OwnerType string

const (
	OwnerUser         OwnerType = "USER"
	OwnerOrganization OwnerType = "ORGANIZATION"
)

type Visibility string

const (
	Private  Visibility = "private"
	Internal Visibility = "internal"
	Public   Visibility = "public"
)

func (v Visibility) ValidFor(owner OwnerType) bool {
	return v == Private || v == Public || v == Internal && owner == OwnerOrganization
}

func ValidTypedOwner(ownerType OwnerType, id string) bool {
	switch ownerType {
	case OwnerUser:
		return identity.ValidUserID(id)
	case OwnerOrganization:
		return organization.ValidID(id)
	default:
		return false
	}
}

func ValidOwnerID(id string) bool {
	return repository.ValidOwnerID(id)
}

func ValidID(id string) bool { return repository.ValidResourceID(id) }

type Repository struct {
	ViewerCanDelete                 bool
	EnterpriseLinkRevision          int64
	ViewerPermissions               auth.RepositoryPermissions
	ID, OwnerID, Name, Slug, Status string
	PreviousStatus                  string
	DeletedAt, RestoreUntil         time.Time
	ArchiveReason                   string
	// InteractionGroupID is a read projection from the LINE binding authority.
	InteractionGroupID   string
	OwnerType            OwnerType
	Visibility           Visibility
	Address              *Address
	Version              int64
	CreatedAt, UpdatedAt time.Time
}

func (r Repository) ReadableState() bool { return r.Status == "ACTIVE" || r.Status == "ARCHIVED" }

type ArchiveChange struct {
	Archived         bool
	FullName, Reason string
	Version          int64
}

func (r Repository) Archive(change ArchiveChange, now time.Time) (Repository, error) {
	if !r.ReadableState() || r.Version != change.Version || r.Version >= repository.MaxResourceNumber {
		return Repository{}, ErrConflict
	}
	if now.IsZero() || change.FullName != r.OwnerID+"/"+r.Slug || utf8.RuneCountInString(change.Reason) > 500 || change.Archived != (change.Reason != "") {
		return Repository{}, ErrInput
	}
	target := "ACTIVE"
	if change.Archived {
		target = "ARCHIVED"
	}
	if r.Status == target {
		if r.ArchiveReason != change.Reason {
			return Repository{}, ErrConflict
		}
		return r, nil
	}
	r.ArchiveReason, r.Status, r.Version, r.UpdatedAt = change.Reason, target, r.Version+1, now
	return r, nil
}

func (r Repository) Rename(version int64, name, slug string, now time.Time) (Repository, error) {
	if r.Status != "ACTIVE" || r.Version != version || r.Version >= repository.MaxResourceNumber || now.IsZero() {
		return Repository{}, ErrConflict
	}
	if !ValidName(name) || !ValidSlug(slug) {
		return Repository{}, ErrInput
	}
	if r.Name != name || r.Slug != slug {
		r.Name, r.Slug, r.Version, r.UpdatedAt = name, slug, r.Version+1, now
	}
	return r, nil
}

func (r Repository) ChangeAddress(expectedVersion int64, address Address, now time.Time) (Repository, error) {
	if r.Status != "ACTIVE" || r.Version != expectedVersion || now.IsZero() {
		return Repository{}, ErrConflict
	}
	if !address.Valid() {
		return Repository{}, ErrInput
	}
	r.Address, r.Version, r.UpdatedAt = &address, r.Version+1, now
	return r, nil
}

// MatchesActive reports whether the current stored repository still matches this scope.
func (r Repository) MatchesActive(id, ownerID, status string) bool {
	return r.ID == id && r.OwnerID == ownerID && status == "ACTIVE"
}

// GroupObservation records a LINE interaction binding. Users are discovery
// candidates, never an authorization grant.
type GroupObservation struct {
	GroupID, Status, EventID string
	At                       time.Time
	Users                    []string
}

type VisibilitySettings struct {
	Visibility                 Visibility
	Version                    int64
	EnterpriseAudienceRevision int64
}
