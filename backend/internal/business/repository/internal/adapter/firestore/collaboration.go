package firestore

import (
	"context"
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
	Version string              `firestore:"version,omitempty"`
}

func (s *Store) collaborationRef(repositoryID, actor string) *firestore.DocumentRef {
	return s.repositoryRef(repositoryID).Collection("collaborations").Doc(firestorekey.Digest([]byte(actor)))
}

// AllowsRepository checks the current repository and grant in the caller's transaction.
func (s *Store) AllowsRepository(tx *firestore.Transaction, id, owner, actor string, permission auth.RepositoryPermission) (bool, error) {
	if !repository.ValidID(id) || !identity.ValidUserID(actor) {
		return false, nil
	}
	current, err := decode(tx.Get(s.repositoryRef(id)))
	if err == repository.ErrNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if current.OwnerID != owner || current.Status != "ACTIVE" {
		return false, nil
	}
	_, role, err := s.repositoryRole(tx, current, actor)
	return err == nil && role.Allows(permission), err
}

func (s *Store) repositoryRole(tx *firestore.Transaction, current repository.Repository, actor string) ([]string, auth.RepositoryRole, error) {
	scope := auth.OwnerScope{Type: auth.OwnerType(current.OwnerType), OwnerID: current.OwnerID}
	owners, err := s.formalOwners(tx, current)
	if err != nil || owners == nil {
		return owners, "", err
	}
	formal := ""
	if slices.Contains(owners, actor) {
		formal = actor
	}
	if role := scope.RepositoryRoleFor(actor, formal, ""); role.Valid() {
		return owners, role, nil
	}
	snapshot, err := tx.Get(s.collaborationRef(current.ID, actor))
	if status.Code(err) == codes.NotFound {
		return owners, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	var grant collaborationDocument
	if err := snapshot.DataTo(&grant); err != nil {
		return nil, "", err
	}
	role := scope.RepositoryRoleFor(actor, formal, grant.Role)
	if grant.ActorID != actor || !role.Valid() {
		return nil, "", repository.ErrUnavailable
	}
	// A governance freeze removes the management action while keeping the
	// independently granted content and maintenance permissions available.
	if len(owners) == 0 && role == auth.RoleAdmin {
		role = auth.RoleMaintain
	}
	return owners, role, nil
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

// SetCollaboration creates or changes a grant, or revokes it when role is empty.
// Ownership is a separate relationship and is never modified by this operation.
func (s *Store) SetCollaboration(ctx context.Context, id, actor, target string, role auth.RepositoryRole) error {
	if !repository.ValidID(id) || !identity.ValidUserID(actor) || !identity.ValidUserID(target) || role != "" && !role.Valid() {
		return repository.ErrInput
	}
	if !s.ready() {
		return repository.ErrUnavailable
	}
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, err := decode(tx.Get(s.repositoryRef(id)))
		if err != nil {
			return err
		}
		if current.Status != "ACTIVE" {
			return repository.ErrNotFound
		}
		owners, actorRole, err := s.repositoryRole(tx, current, actor)
		if err != nil {
			return err
		}
		if len(owners) == 0 || !actorRole.Allows(auth.ManageRepositoryAccess) {
			return repository.ErrNotFound
		}
		if slices.Contains(owners, target) || current.OwnerType == repository.OwnerType(auth.Personal) && role != "" && role != auth.RoleWrite {
			return repository.ErrInput
		}
		ref := s.collaborationRef(id, target)
		if role == "" {
			return tx.Delete(ref)
		}
		index := s.channel().Collection("repositoryUsers").Doc(firestorekey.Digest([]byte(target))).Collection("repositories").Doc(id)
		if err := tx.Set(index, map[string]any{"repositoryId": id}); err != nil {
			return err
		}
		return tx.Set(ref, collaborationDocument{ActorID: target, Role: role})
	})
}
