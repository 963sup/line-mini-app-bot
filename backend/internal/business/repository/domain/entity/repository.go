package entity

import (
	"errors"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
	"regexp"
	"time"

	identitydomain "github.com/963sup/line-mini-app-bot/internal/business/identity/domain"
	"github.com/963sup/line-mini-app-bot/internal/business/organization/domain/organizationid"
)

var ErrNotFound = errors.New("repository not found")

var ErrUnavailable = errors.New("repository unavailable")

var ErrCursor = errors.New("invalid repository cursor")

var ErrInput = errors.New("invalid repository input")

var ErrConflict = errors.New("repository version conflict")

var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

type OwnerType string

const (
	OwnerUser         OwnerType = "USER"
	OwnerOrganization OwnerType = "ORGANIZATION"
)

func ValidTypedOwner(ownerType OwnerType, id string) bool {
	switch ownerType {
	case OwnerUser:
		return identitydomain.ValidUserID(id)
	case OwnerOrganization:
		return organizationid.Valid(id)
	default:
		return false
	}
}

func ValidOwnerID(id string) bool {
	return ValidTypedOwner(OwnerUser, id) || ValidTypedOwner(OwnerOrganization, id)
}

func ValidID(id string) bool { return idPattern.MatchString(id) }

type Repository struct {
	ViewerRole                auth.RepositoryRole
	ID, OwnerID, Name, Status string
	// InteractionGroupID is a read projection from the LINE binding authority.
	// It is never persisted as Repository state or used for authorization.
	InteractionGroupID   string
	OwnerType            OwnerType
	Address              *Address
	Version              int64
	CreatedAt, UpdatedAt time.Time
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
