package firestore

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	repository "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Store) organizationMember(tx *firestore.Transaction, current repository.Repository, target string) (bool, error) {
	if current.OwnerType != repository.OwnerOrganization {
		return false, nil
	}
	if s.OrganizationVisible == nil {
		return false, repository.ErrUnavailable
	}
	return s.OrganizationVisible(tx, s.channel(), current.OwnerID, target)
}

// InvitationAuthority reads the governance and grant facts used by both issuance and acceptance.
func (s *Store) InvitationAuthority(tx *firestore.Transaction, root *firestore.DocumentRef, id, issuer, target, role string) (string, error) {
	if !s.ready() || root.Path != s.channel().Path || !repository.ValidID(id) || !identity.ValidUserID(issuer) || !identity.ValidUserID(target) || issuer == target {
		return "", repository.ErrNotFound
	}
	current, owners, err := s.collaborationManager(tx, id, issuer)
	if err != nil {
		return "", err
	}
	if current.Status != "ACTIVE" {
		return "", repository.ErrConflict
	}
	if !repository.ValidCollaborationRole(current.OwnerType, auth.RepositoryRole(role)) {
		return "", repository.ErrInput
	}
	active, err := s.ActiveAccount(tx, target)
	if err != nil {
		return "", err
	}
	if !active {
		return "", repository.ErrNotFound
	}
	member, err := s.organizationMember(tx, current, target)
	if err != nil {
		return "", err
	}
	if member {
		return "", repository.ErrConflict
	}
	if _, err = tx.Get(s.collaborationRef(id, target)); err == nil {
		return "", repository.ErrConflict
	} else if status.Code(err) != codes.NotFound {
		return "", err
	}
	delegation := ""
	var governanceRevision int64
	if current.OwnerType == repository.OwnerOrganization {
		if s.EffectiveOwners == nil {
			return "", repository.ErrUnavailable
		}
		_, governanceRevision, err = s.EffectiveOwners(tx, root, current.OwnerID)
		if err != nil {
			return "", err
		}
		if slices.Contains(owners, target) || governanceRevision < 1 {
			return "", repository.ErrNotFound
		}
		if !slices.Contains(owners, issuer) {
			delegation, err = s.inviterDelegation(tx, current, issuer)
			if err != nil {
				return "", err
			}
			if delegation == "" {
				return "", repository.ErrNotFound
			}
		}
	}
	return firestorekey.Encode(string(current.OwnerType), current.OwnerID, strconv.FormatInt(current.Version, 10), strconv.FormatInt(governanceRevision, 10), delegation), nil
}

// Bind a pending invitation to a live delegation, including its version so retracting
// and later granting the same role cannot revive an older invitation.
func (s *Store) inviterDelegation(tx *firestore.Transaction, current repository.Repository, actor string) (string, error) {
	snap, err := tx.Get(s.collaborationRef(current.ID, actor))
	if err == nil {
		grant, err := readCollaboration(snap)
		if err != nil {
			return "", err
		}
		if grant.Role.Allows(auth.ManageRepositoryAccess) {
			return grant.Version, nil
		}
	} else if status.Code(err) != codes.NotFound {
		return "", err
	}
	if s.OrganizationDelegations == nil {
		return "", repository.ErrUnavailable
	}
	base, teams, err := s.OrganizationDelegations(tx, s.channel(), current.OwnerID, actor)
	if err != nil || base != "" {
		return base, err
	}
	ids := make([]string, 0, len(teams))
	for id := range teams {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		row, err := tx.Get(s.repositoryRef(current.ID).Collection("teamGrants").Doc(id))
		if status.Code(err) == codes.NotFound {
			continue
		}
		if err != nil {
			return "", err
		}
		role, err := teamGrantRole(row)
		if err != nil {
			return "", err
		}
		if role.Allows(auth.ManageRepositoryAccess) {
			return firestorekey.Encode("team", id, teams[id], row.UpdateTime.UTC().Format(time.RFC3339Nano)), nil
		}
	}
	return "", nil
}

func (s *Store) writeCollaboration(tx *firestore.Transaction, id, target string, role auth.RepositoryRole, version string) error {
	index := s.channel().Collection("repositoryUsers").Doc(firestorekey.Digest([]byte(target))).Collection("repositories").Doc(id)
	if err := tx.Set(index, map[string]any{"repositoryId": id}); err != nil {
		return err
	}
	return tx.Set(s.collaborationRef(id, target), collaborationDocument{ActorID: target, Role: role, Version: version})
}

// AcceptInvitation records the grant and receipt in the same transaction as Membership's decision.
func (s *Store) AcceptInvitation(tx *firestore.Transaction, root *firestore.DocumentRef, id, issuer, target, role, invitationKey string) error {
	if _, err := s.InvitationAuthority(tx, root, id, issuer, target, role); err != nil {
		return err
	}
	if len(invitationKey) != 64 || !repository.ValidCollaborationVersion(invitationKey) {
		return repository.ErrInput
	}
	current, err := decode(tx.Get(s.repositoryRef(id)))
	if err != nil {
		return err
	}
	version := firestorekey.Encode("invitation", invitationKey)
	if err := s.writeCollaboration(tx, id, target, auth.RepositoryRole(role), version); err != nil {
		return err
	}
	return tx.Create(s.repositoryRef(id).Collection("collaborationAudits").Doc(version), collaborationAudit{
		ScopeType: strings.ToLower(string(current.OwnerType)), ScopeID: current.OwnerID, RepositoryID: id, ActorID: target, Change: collaborationChangeDocument{Action: repository.GrantCollaboration, Target: target, Role: auth.RepositoryRole(role), RequestID: version}, NewVersion: version,
	})
}

// HasAcceptedInvitation verifies the original scope and grant version for receipt replay.
func (s *Store) HasAcceptedInvitation(tx *firestore.Transaction, root *firestore.DocumentRef, id, target, invitationKey string) (bool, error) {
	if !s.ready() || root.Path != s.channel().Path || !repository.ValidID(id) || !identity.ValidUserID(target) || !repository.ValidCollaborationVersion(invitationKey) {
		return false, nil
	}
	current, err := decode(tx.Get(s.repositoryRef(id)))
	if err == repository.ErrNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !current.ReadableState() {
		return false, nil
	}
	version := firestorekey.Encode("invitation", invitationKey)
	docs, err := tx.GetAll([]*firestore.DocumentRef{s.collaborationRef(id, target), s.repositoryRef(id).Collection("collaborationAudits").Doc(version)})
	if err != nil {
		return false, err
	}
	if !docs[0].Exists() || !docs[1].Exists() {
		return false, nil
	}
	grant, err := readCollaboration(docs[0])
	if err != nil {
		return false, err
	}
	var receipt collaborationAudit
	if err := docs[1].DataTo(&receipt); err != nil {
		return false, err
	}
	return grant.UserID == target && grant.Version == version && receipt.ScopeType == strings.ToLower(string(current.OwnerType)) && receipt.ScopeID == current.OwnerID && receipt.RepositoryID == id && receipt.NewVersion == version && receipt.Change.Target == target && receipt.Change.Role == grant.Role, nil
}
