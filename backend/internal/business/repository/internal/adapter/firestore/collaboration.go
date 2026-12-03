package firestore

import (
	"slices"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"

	identity "github.com/963sup/line-mini-app-bot/internal/business/identity"
	repository "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type collaborationDocument struct {
	ActorID string              `firestore:"actorId"`
	Role    auth.RepositoryRole `firestore:"role"`
	Version string              `firestore:"version"`
}

func (s *Store) collaborationRef(repositoryID, actor string) *firestore.DocumentRef {
	return s.repositoryRef(repositoryID).Collection("collaborations").Doc(firestorekey.Digest([]byte(actor)))
}

// AllowsRepository checks the current repository and grant in the caller's transaction.
func (s *Store) AllowsRepository(tx *firestore.Transaction, id, owner, actor string, permission auth.RepositoryPermission) (bool, error) {
	currentOwner, allowed, err := s.repositoryPermission(tx, id, actor, permission)
	return currentOwner == owner && allowed, err
}

// CanReadReference evaluates the permission of the current repository owner for a stable repository ID.
func (s *Store) CanReadReference(tx *firestore.Transaction, id, actor string, permission auth.RepositoryPermission) (bool, error) {
	if permission != auth.ViewRepository && permission != auth.ViewRepositoryCollaboration {
		return false, nil
	}
	_, allowed, err := s.repositoryPermission(tx, id, actor, permission)
	return allowed, err
}

func (s *Store) repositoryPermission(tx *firestore.Transaction, id, actor string, permission auth.RepositoryPermission) (string, bool, error) {
	if !repository.ValidID(id) || actor != "" && !identity.ValidUserID(actor) {
		return "", false, nil
	}
	current, err := decode(tx.Get(s.repositoryRef(id)))
	if err == repository.ErrNotFound {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if !current.ReadableState() {
		return "", false, nil
	}
	_, permissions, err := s.repositoryPermissions(tx, current, actor)
	return current.OwnerID, err == nil && permissions.Allows(permission), err
}

func (s *Store) repositoryPermissions(tx *firestore.Transaction, current repository.Repository, actor string) ([]string, auth.RepositoryPermissions, error) {
	if !current.ReadableState() {
		return nil, 0, nil
	}
	owners, permissions, err := s.effectiveGrants(tx, current, actor)
	if current.Status == "ARCHIVED" {
		permissions = permissions.Archived()
	}
	return owners, permissions, err
}

func (s *Store) effectiveGrants(tx *firestore.Transaction, current repository.Repository, actor string) ([]string, auth.RepositoryPermissions, error) {
	if actor == "" && current.Visibility == repository.Public {
		owners, err := s.formalOwners(tx, current)
		if err != nil || owners == nil {
			return nil, 0, err
		}
		return owners, auth.RepositoryAudiencePermissions(), nil
	}
	if !identity.ValidUserID(actor) {
		return nil, 0, nil
	}
	if s.ActiveAccount != nil {
		active, err := s.ActiveAccount(tx, actor)
		if err != nil || !active {
			return nil, 0, err
		}
	}
	owners, err := s.formalOwners(tx, current)
	if err != nil || owners == nil {
		return owners, 0, err
	}
	scope := auth.OwnerScope{Type: auth.OwnerType(current.OwnerType), OwnerID: current.OwnerID}
	if slices.Contains(owners, actor) {
		return owners, auth.RoleAdmin.Permissions(), nil
	}
	var permissions auth.RepositoryPermissions
	switch current.Visibility {
	case repository.Public:
		permissions = auth.RepositoryAudiencePermissions()
	case repository.Internal:
		if s.EnterpriseAudienceRevision != nil {
			revision, err := s.EnterpriseAudienceRevision(tx, s.channel(), current.OwnerID, actor)
			if err != nil {
				return nil, 0, err
			}
			if revision > 0 && revision == current.EnterpriseLinkRevision {
				permissions = auth.RepositoryAudiencePermissions()
			}
		}
	}
	if current.OwnerType == repository.OwnerOrganization && s.BaseRepositoryRole != nil {
		role, err := s.BaseRepositoryRole(tx, s.channel(), current.OwnerID, actor)
		if err != nil {
			return nil, 0, err
		}
		permissions |= role.Permissions()
	}
	snapshot, err := tx.Get(s.collaborationRef(current.ID, actor))
	if err == nil {
		var grant collaborationDocument
		if err := snapshot.DataTo(&grant); err != nil {
			return nil, 0, err
		}
		role := scope.RepositoryRoleFor(actor, "", grant.Role)
		if grant.ActorID != actor || !repository.ValidCollaborationVersion(grant.Version) || !role.Valid() {
			return nil, 0, repository.ErrUnavailable
		}
		permissions |= role.Permissions()
	} else if status.Code(err) != codes.NotFound {
		return nil, 0, err
	}
	if current.OwnerType == repository.OwnerOrganization && s.RepositoryTeams != nil {
		teamPermissions, err := s.teamPermissions(tx, current, actor)
		if err != nil {
			return nil, 0, err
		}
		permissions |= teamPermissions
	}
	// Governance requires a current formal Owner. Other permissions survive a freeze.
	if len(owners) == 0 {
		permissions = permissions.Without(auth.ManageRepositoryAccess).Without(auth.ChangeRepositoryArchive)
	}
	return owners, permissions, nil
}

func (s *Store) formalOwners(tx *firestore.Transaction, current repository.Repository) ([]string, error) {
	if current.OwnerType == repository.OwnerOrganization {
		if s.FormalOwners == nil {
			return nil, repository.ErrUnavailable
		}
		return s.FormalOwners(tx, s.channel(), current.OwnerID)
	}
	return []string{current.OwnerID}, nil
}
