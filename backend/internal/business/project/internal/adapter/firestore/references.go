package firestore

import (
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
	projectApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/dto"
	projectApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/port"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

import (
	"context"
	"errors"
	"time"

	firestoreutil "github.com/963sup/line-mini-app-bot/internal/platform/firestore"

	"cloud.google.com/go/firestore"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

func itemReference(d itemDocument) projectDomainEntity.Reference {
	if d.ItemStatus == "" {
		d.ItemStatus = "todo"
	}
	return projectDomainEntity.Reference{ItemStatus: d.ItemStatus, ID: d.ID, SourceRepositoryID: d.SourceRepositoryID, SourceType: d.SourceType, SourceID: d.SourceID}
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
	ref.SourceRepositoryID = source.ID
	if ref.SourceType == "issue" {
		i, err := s.sourceIssue(tx, actor, source, ref.SourceID)
		if err != nil {
			return projectDomainEntity.Reference{}, err
		}
		ref.SourceTitle, ref.SourceState = i.Title, i.State
		return ref, nil
	}
	if err := s.checkSourceRepository(tx, actor, source); err != nil {
		return projectDomainEntity.Reference{}, err
	}
	if ref.SourceType == "discussion" {
		if s.Sources.Discussion == nil {
			return projectDomainEntity.Reference{}, projectDomainEntity.ErrUnavailable
		}
		title, err := s.Sources.Discussion(tx, s.channel(), source.ID, ref.SourceID)
		ref.SourceTitle = title
		return ref, err
	}
	if s.Sources.Object == nil {
		return projectDomainEntity.Reference{}, projectDomainEntity.ErrUnavailable
	}
	obj, err := s.Sources.Object(tx, s.channel(), source.ID, ref.SourceID)
	if err != nil {
		return projectDomainEntity.Reference{}, err
	}
	ref.SourceVersion, ref.SourceTitle, ref.SourceState = obj.Version, obj.Name, obj.Status
	ref.Quantity, ref.Unit, ref.CompletedQuantity, ref.Type = obj.Quantity, obj.Unit, obj.CompletedQuantity, obj.Type
	return ref, nil
}

func (s *Store) ListReferences(ctx context.Context, r projectApplicationPort.Scope, actor, pid, token string, hydrate bool) (result projectApplicationDto.ReferencePage, err error) {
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
	authorized := make(map[string]projectDomainEntity.Source)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = projectApplicationDto.ReferencePage{Items: []projectDomainEntity.Reference{}}
		if e := s.checkProjectOwner(tx, r, root); e != nil {
			return e
		}
		snap, e := tx.Get(parent)
		if _, e = decodeProject(snap, e, r); e != nil {
			return e
		}
		snaps, e := tx.Documents(q).GetAll()
		if e != nil {
			return e
		}
		more := len(snaps) > 20
		if more {
			snaps = snaps[:20]
		}
		for _, snap := range snaps {
			d, e := decodeItem(snap, pid)
			if e != nil {
				return e
			}
			ref := itemReference(d)
			selected := projectDomainEntity.Source{ID: r.SourceRepositoryID, OwnerType: r.OwnerType, OwnerID: r.OwnerID}
			allowed := hydrate
			if ref.SourceRepositoryID != r.SourceRepositoryID {
				allowed = false
				source, checked := authorized[ref.SourceRepositoryID]
				if !checked && r.Sources != nil {
					var authErr error
					source, authErr = r.Sources.Authorize(ctx, actor, ref.SourceRepositoryID, "", "")
					if errors.Is(authErr, context.Canceled) || errors.Is(authErr, context.DeadlineExceeded) {
						return authErr
					}
					if authErr != nil {
						source = projectDomainEntity.Source{}
					}
					authorized[ref.SourceRepositoryID] = source
				}
				if source.ID == ref.SourceRepositoryID {
					selected = source
					allowed = true
				}
			} else {
				ref.SourceRepositoryID = r.SourceRepositoryID
			}
			ref.SourceUnavailable = true
			if allowed {
				_, linkErr := tx.Get(parent.Collection("linkedRepositories").Doc(selected.ID))
				if linkErr != nil && status.Code(linkErr) != codes.NotFound {
					return linkErr
				}
				allowed = linkErr == nil
			}
			if allowed {
				current, e := s.sourceReference(tx, r.Actor, selected, ref)
				if e == nil {
					ref = current
					ref.SourceUnavailable = false
				} else if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) || status.Code(e) == codes.Canceled || status.Code(e) == codes.DeadlineExceeded {
					return e
				}
			}
			result.Items = append(result.Items, ref)
		}
		if more {
			result.NextCursor = firestorekey.EncodeCursor(scope, snaps[len(snaps)-1].Ref.ID)
		}
		return nil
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
		if e := s.checkProjectOwner(tx, r, root); e != nil {
			return e
		}
		snap, e := tx.Get(parent)
		current, e := decodeProject(snap, e, r)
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
			d := itemDocument{SourceRepositoryID: ref.SourceRepositoryID, SchemaVersion: 2, ID: itemID, ProjectID: pid, SourceType: ref.SourceType, SourceID: ref.SourceID, CreatedBy: actor, CreatedAt: now}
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
	return s.Get(ctx, r, pid)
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
		if e := s.checkProjectOwner(tx, r, root); e != nil {
			return e
		}
		snap, e := tx.Get(parent)
		current, e := decodeProject(snap, e, r)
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
