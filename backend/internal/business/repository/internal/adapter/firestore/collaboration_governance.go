package firestore

import (
	"context"
	"slices"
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

type collaborationAudit struct {
	ScopeType    string                      `firestore:"scopeType"`
	ScopeID      string                      `firestore:"scopeId"`
	RepositoryID string                      `firestore:"repositoryId"`
	ActorID      string                      `firestore:"actorId"`
	Change       collaborationChangeDocument `firestore:"change"`
	BeforeRole   auth.RepositoryRole         `firestore:"beforeRole"`
	NewVersion   string                      `firestore:"newVersion"`
	At           time.Time                   `firestore:"committedAt,serverTimestamp"`
}

type collaborationChangeDocument struct {
	Action          repository.CollaborationAction `firestore:"action"`
	Target          string                         `firestore:"targetUserId"`
	Role            auth.RepositoryRole            `firestore:"role"`
	RequestID       string                         `firestore:"requestId"`
	ExpectedVersion string                         `firestore:"expectedVersion"`
}

func (s *Store) collaborationOwner(tx *firestore.Transaction, id, actor string) (repository.Repository, error) {
	current, err := decode(tx.Get(s.repositoryRef(id)))
	if err != nil {
		return current, err
	}
	if !current.ReadableState() {
		return current, repository.ErrNotFound
	}
	owners, err := s.formalOwners(tx, current)
	if err != nil {
		return current, err
	}
	if !slices.Contains(owners, actor) {
		return current, repository.ErrNotFound
	}
	if s.ActiveAccount == nil {
		return current, repository.ErrUnavailable
	}
	active, err := s.ActiveAccount(tx, actor)
	if err == nil && !active {
		err = repository.ErrNotFound
	}
	return current, err
}

// collaborationManager uses the same effective permissions as the resource's other entry points.
func (s *Store) collaborationManager(tx *firestore.Transaction, id, actor string) (repository.Repository, []string, error) {
	current, err := decode(tx.Get(s.repositoryRef(id)))
	if err != nil {
		return current, nil, err
	}
	if s.ActiveAccount == nil {
		return current, nil, repository.ErrUnavailable
	}
	owners, permissions, err := s.repositoryPermissions(tx, current, actor)
	if err != nil {
		return current, nil, err
	}
	if !permissions.Allows(auth.ManageRepositoryAccess) && !(current.Status == "ARCHIVED" && permissions.Allows(auth.ChangeRepositoryArchive)) {
		return current, nil, repository.ErrNotFound
	}
	return current, owners, nil
}

func readCollaboration(snap *firestore.DocumentSnapshot) (repository.Collaboration, error) {
	var doc collaborationDocument
	if err := snap.DataTo(&doc); err != nil {
		return repository.Collaboration{}, err
	}
	if !identity.ValidUserID(doc.ActorID) || snap.Ref.ID != firestorekey.Digest([]byte(doc.ActorID)) ||
		!doc.Role.Valid() || !repository.ValidCollaborationVersion(doc.Version) {
		return repository.Collaboration{}, repository.ErrUnavailable
	}
	return repository.Collaboration{UserID: doc.ActorID, Role: doc.Role, Version: doc.Version}, nil
}

func (s *Store) ListCollaborations(ctx context.Context, id, actor, cursor string) (repository.CollaborationPage, error) {
	return s.listCollaborations(ctx, id, actor, cursor, "")
}

// ListOutsideCollaborators projects current grants in one organization-owned repository.
// The owner, organization membership and account status share the page's read snapshot.
func (s *Store) ListOutsideCollaborators(ctx context.Context, organizationID, id, actor, cursor string) (repository.CollaborationPage, error) {
	if !repository.ValidTypedOwner(repository.OwnerOrganization, organizationID) {
		return repository.CollaborationPage{}, repository.ErrNotFound
	}
	return s.listCollaborations(ctx, id, actor, cursor, organizationID)
}

func (s *Store) listCollaborations(ctx context.Context, id, actor, cursor, organizationID string) (repository.CollaborationPage, error) {
	page := repository.CollaborationPage{}
	if !repository.ValidID(id) || !identity.ValidUserID(actor) {
		return page, repository.ErrNotFound
	}
	if !s.ready() {
		return page, repository.ErrUnavailable
	}
	const pageSize = 50
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, owners, err := s.collaborationManager(tx, id, actor)
		if err != nil {
			return err
		}
		page = repository.CollaborationPage{Items: []repository.Collaboration{}}
		scope := []string{s.ChannelID, id, actor, "collaborations"}
		if organizationID != "" {
			if current.OwnerType != repository.OwnerOrganization || current.OwnerID != organizationID || !slices.Contains(owners, actor) {
				return repository.ErrNotFound
			}
			if s.OrganizationVisible == nil || s.ActiveAccount == nil {
				return repository.ErrUnavailable
			}
			scope = append(scope, "outside", organizationID)
		}
		query := s.repositoryRef(id).Collection("collaborations").OrderBy(firestore.DocumentID, firestore.Asc).Limit(pageSize + 1)
		if cursor != "" {
			last, ok := firestorekey.DecodeCursor(cursor, scope)
			if len(cursor) > 1024 || !ok || !repository.ValidCollaborationVersion(last) {
				return repository.ErrCursor
			}
			query = query.StartAfter(last)
		}
		rows, err := tx.Documents(query).GetAll()
		if err != nil {
			return err
		}
		if len(rows) > pageSize {
			next := firestorekey.EncodeCursor(scope, rows[pageSize-1].Ref.ID)
			page.NextCursor = &next
			rows = rows[:pageSize]
		}
		for _, row := range rows {
			grant, err := readCollaboration(row)
			if err != nil {
				return err
			}
			if grant.UserID == actor {
				continue
			}
			if organizationID != "" {
				member, err := s.OrganizationVisible(tx, s.channel(), organizationID, grant.UserID)
				if err != nil {
					return err
				}
				if member {
					continue
				}
				active, err := s.ActiveAccount(tx, grant.UserID)
				if err != nil {
					return err
				}
				if !active {
					continue
				}
			}
			page.Items = append(page.Items, grant)
		}
		return nil
	}, firestore.ReadOnly)
	return page, err
}

func (s *Store) ChangeCollaboration(ctx context.Context, id, actor string, change repository.CollaborationChange) error {
	if !repository.ValidID(id) || !identity.ValidUserID(actor) {
		return repository.ErrNotFound
	}
	if !s.ready() {
		return repository.ErrUnavailable
	}
	receiptID := firestorekey.Encode(actor, change.RequestID)
	audit := s.repositoryRef(id).Collection("collaborationAudits").Doc(receiptID)
	payload := collaborationChangeDocument{
		Action: change.Action, Target: change.Target, Role: change.Role,
		RequestID: change.RequestID, ExpectedVersion: change.ExpectedVersion,
	}
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, owners, err := s.collaborationManager(tx, id, actor)
		if err != nil {
			return err
		}
		if current.Status == "ARCHIVED" && change.Action != repository.RevokeCollaboration {
			return repository.ErrConflict
		}
		if (change.Action != repository.RevokeCollaboration && slices.Contains(owners, change.Target)) || change.Target == actor || !identity.ValidUserID(change.Target) || !change.ValidFor(current.OwnerType) {
			return repository.ErrInput
		}
		oldAudit, err := tx.Get(audit)
		if err == nil {
			var record collaborationAudit
			if err := oldAudit.DataTo(&record); err != nil {
				return err
			}
			if record.ActorID != actor || record.Change != payload {
				return repository.ErrConflict
			}
			return nil
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		ref := s.collaborationRef(id, change.Target)
		oldGrant, err := tx.Get(ref)
		var before repository.Collaboration
		switch {
		case err == nil:
			before, err = readCollaboration(oldGrant)
			if err != nil {
				return err
			}
		case status.Code(err) != codes.NotFound:
			return err
		}
		if !change.Matches(before) {
			return repository.ErrConflict
		}
		record := collaborationAudit{ScopeType: strings.ToLower(string(current.OwnerType)), ScopeID: current.OwnerID, RepositoryID: id, ActorID: actor, Change: payload, BeforeRole: before.Role}
		if change.Action == repository.RevokeCollaboration {
			if err := tx.Delete(ref); err != nil {
				return err
			}
		} else {
			if s.ActiveAccount == nil {
				return repository.ErrUnavailable
			}
			active, err := s.ActiveAccount(tx, change.Target)
			if err != nil {
				return err
			}
			if !active {
				return repository.ErrInput
			}
			if change.Action == repository.GrantCollaboration {
				member, err := s.organizationMember(tx, current, change.Target)
				if err != nil {
					return err
				}
				if !member {
					return repository.ErrInvitationRequired
				}
			}
			record.NewVersion = receiptID
			if err := s.writeCollaboration(tx, id, change.Target, change.Role, receiptID); err != nil {
				return err
			}
		}
		return tx.Create(audit, record)
	})
}
