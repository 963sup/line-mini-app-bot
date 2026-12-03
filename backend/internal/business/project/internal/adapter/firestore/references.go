package firestore

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
	projectApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/dto"
	projectApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/port"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/writeoutcome"
)

import (
	"context"
	"errors"
	"time"

	firestoreutil "github.com/963sup/line-mini-app-bot/internal/platform/firestore"

	"cloud.google.com/go/firestore"

	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

func itemReference(d itemDocument) projectDomainEntity.Reference {
	return projectDomainEntity.Reference{Archived: d.Archived, ItemStatus: d.ItemStatus, ID: d.ID, SourceRepositoryID: d.SourceRepositoryID, SourceType: d.SourceType, SourceID: d.SourceID}
}

func referenceID(pid string, r projectDomainEntity.Reference) string {
	return firestorekey.JSONDigest([]string{"project-repository-reference", pid, r.SourceRepositoryID, r.SourceType, "", r.SourceID})[:32]
}

func (s *Store) checkSourceRepository(tx *firestore.Transaction, actor string, source projectDomainEntity.Source) error {
	if s.Sources.RepositoryAccess == nil {
		return projectDomainEntity.ErrUnavailable
	}
	active, err := s.Sources.RepositoryAccess(tx, source.ID, source.OwnerType, source.OwnerID, actor)
	if err != nil {
		return err
	}
	if !active {
		return projectcontract.ErrNotFound
	}
	return nil
}

func (s *Store) sourceReference(tx *firestore.Transaction, actor string, source projectDomainEntity.Source, ref projectDomainEntity.Reference) (projectDomainEntity.Reference, error) {
	if err := s.checkSourceRepository(tx, actor, source); err != nil {
		return projectDomainEntity.Reference{}, err
	}
	ref.SourceRepositoryID = source.ID
	return s.readReference(tx, ref)
}

func referenceReadPermission(kind string) auth.RepositoryPermission {
	if kind == "issue" || kind == "discussion" {
		return auth.ViewRepositoryCollaboration
	}
	return auth.ViewRepository
}

func (s *Store) readReference(tx *firestore.Transaction, ref projectDomainEntity.Reference) (projectDomainEntity.Reference, error) {
	if ref.SourceType == "issue" {
		if s.Sources.Issue == nil {
			return ref, projectDomainEntity.ErrUnavailable
		}
		var err error
		ref.SourceTitle, ref.SourceState, err = s.Sources.Issue(tx, s.channel(), ref.SourceRepositoryID, ref.SourceID)
		if status.Code(err) == codes.NotFound {
			return ref, projectDomainEntity.ErrInput
		}
		return ref, err
	}
	if ref.SourceType == "discussion" {
		if s.Sources.Discussion == nil {
			return projectDomainEntity.Reference{}, projectDomainEntity.ErrUnavailable
		}
		title, err := s.Sources.Discussion(tx, s.channel(), ref.SourceRepositoryID, ref.SourceID)
		ref.SourceTitle = title
		return ref, err
	}
	if s.Sources.Object == nil {
		return projectDomainEntity.Reference{}, projectDomainEntity.ErrUnavailable
	}
	obj, err := s.Sources.Object(tx, s.channel(), ref.SourceRepositoryID, ref.SourceID)
	if err != nil {
		return projectDomainEntity.Reference{}, err
	}
	ref.SourceVersion, ref.SourceTitle, ref.SourceState = obj.Version, obj.Name, obj.Status
	ref.Quantity, ref.Unit, ref.CompletedQuantity, ref.Type = obj.Quantity, obj.Unit, obj.CompletedQuantity, obj.Type
	return ref, nil
}

func (s *Store) ListReferences(ctx context.Context, r projectApplicationPort.Scope, actor, pid, token string) (result projectApplicationDto.ReferencePage, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
	}
	root := s.ownerDoc(r.OwnerType, r.OwnerID)
	parent := root.Collection("projects").Doc(pid)
	scope := []string{"project-references-v1", s.ChannelID, r.OwnerType, r.OwnerID, actor, pid}
	q, e := applyListCursor(parent.Collection("items").OrderBy(firestore.DocumentID, firestore.Asc), token, scope)
	if e != nil {
		return result, e
	}
	if s.Sources.ReadReference == nil {
		return result, projectDomainEntity.ErrUnavailable
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = projectApplicationDto.ReferencePage{Items: []projectDomainEntity.Reference{}}
		snap, e := tx.Get(parent)
		if _, e = s.readProject(tx, snap, e, r); e != nil {
			return e
		}
		type decision struct {
			repositoryID string
			permission   auth.RepositoryPermission
		}
		authorized := map[decision]bool{}
		rows := tx.Documents(q)
		defer rows.Stop()
		for {
			snap, err := rows.Next()
			if err == iterator.Done {
				return nil
			}
			if err != nil {
				return err
			}
			d, e := decodeItem(snap, pid)
			if e != nil {
				return e
			}
			ref := itemReference(d)
			permission := referenceReadPermission(ref.SourceType)
			key := decision{ref.SourceRepositoryID, permission}
			allowed, checked := authorized[key]
			if !checked {
				allowed, e = s.Sources.ReadReference(tx, ref.SourceRepositoryID, actor, permission)
				if e != nil {
					return e
				}
				if allowed {
					_, err := tx.Get(parent.Collection("linkedRepositories").Doc(ref.SourceRepositoryID))
					if err != nil && status.Code(err) != codes.NotFound {
						return err
					}
					allowed = err == nil
				}
				authorized[key] = allowed
			}
			if !allowed {
				continue
			}
			current, err := s.readReference(tx, ref)
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || status.Code(err) == codes.Canceled || status.Code(err) == codes.DeadlineExceeded {
					return err
				}
				continue
			}
			if len(result.Items) == 20 {
				result.NextCursor = firestorekey.EncodeCursor(scope, result.Items[19].ID)
				return nil
			}
			result.Items = append(result.Items, current)
		}
	}, firestore.ReadOnly)
	if err != nil {
		return projectApplicationDto.ReferencePage{}, err
	}
	return result, nil
}

func (s *Store) ChangeReference(ctx context.Context, r projectApplicationPort.Scope, actor, pid string, ref projectDomainEntity.Reference, add bool, version int64) (result projectDomainEntity.Project, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
	}
	root := s.ownerDoc(r.OwnerType, r.OwnerID)
	parent := root.Collection("projects").Doc(pid)
	itemID := ref.ID
	if add {
		itemID = referenceID(pid, ref)
	}
	item := parent.Collection("items").Doc(itemID)
	now := time.Now().UTC().Truncate(time.Microsecond)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, e := tx.Get(parent)
		current, e := s.readProject(tx, snap, e, r)
		if e != nil {
			return e
		}
		if !current.CanEdit(actor) {
			return projectDomainEntity.ErrForbidden
		}
		snap, e = tx.Get(item)
		exists := e == nil
		if e != nil && status.Code(e) != codes.NotFound {
			return e
		}
		if exists {
			d, e := decodeItem(snap, pid)
			if e != nil {
				return e
			}
			if add && referenceID(pid, itemReference(d)) != itemID {
				return projectDomainEntity.ErrUnavailable
			}
		}
		if add {
			selected, e := r.ReferenceSource(ref.SourceRepositoryID)
			if e != nil {
				return e
			}
			if _, e = tx.Get(parent.Collection("linkedRepositories").Doc(selected.ID)); e != nil {
				if status.Code(e) == codes.NotFound {
					return projectDomainEntity.ErrForbidden
				}
				return e
			}
			if _, e = s.sourceReference(tx, r.Actor, selected, ref); e != nil {
				if status.Code(e) == codes.NotFound {
					return projectDomainEntity.ErrInput
				}
				return e
			}
		}
		// Identity-idempotent retries remain safe even after the first write bumped version.
		if exists == add {
			return nil
		}
		if e = projectDomainEntity.CheckUpdate(current, actor, version); e != nil {
			return e
		}
		if current.Version >= projectDomainEntity.MaxVersion {
			return projectDomainEntity.ErrConflict
		}
		updated := current
		updated.Version++
		action := "remove_reference"
		if add {
			action = "add_reference"
			d := newItemDocument(pid, itemID, actor, now, ref)
			if e = tx.Create(item, d); e != nil {
				return e
			}
		} else {
			if _, exists := snap.Data()["latestInspectionId"]; exists {
				return projectDomainEntity.ErrInspectionHistory
			}
			if e = tx.Delete(item); e != nil {
				return e
			}
		}
		return writeProjectChange(tx, parent, current, updated, actor, action)
	})
	if err != nil {
		return result, err
	}
	return writeoutcome.AfterCommit(s.Get(ctx, r, pid))
}

// ReferencePresent rechecks owner and creator in the same read transaction.
func (s *Store) ReferencePresent(ctx context.Context, r projectApplicationPort.Scope, actor, pid string, ref projectDomainEntity.Reference) (present bool, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return false, projectDomainEntity.ErrUnavailable
	}
	root := s.ownerDoc(r.OwnerType, r.OwnerID)
	parent := root.Collection("projects").Doc(pid)
	id := ref.ID
	if id == "" {
		id = referenceID(pid, ref)
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		present = false
		snap, e := tx.Get(parent)
		current, e := s.readProject(tx, snap, e, r)
		if e != nil {
			return e
		}
		if !current.CanEdit(actor) {
			return projectDomainEntity.ErrForbidden
		}
		snap, e = tx.Get(parent.Collection("items").Doc(id))
		if status.Code(e) == codes.NotFound {
			return nil
		}
		if e != nil {
			return e
		}
		d, e := decodeItem(snap, pid)
		if e != nil {
			return e
		}
		if ref.ID == "" && referenceID(pid, itemReference(d)) != id {
			return projectDomainEntity.ErrUnavailable
		}
		present = true
		return nil
	}, firestore.ReadOnly)
	return present, err
}
