package firestore

import (
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
	projectApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/port"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/writeoutcome"
)

import (
	"context"
	"errors"
	"time"

	firestoreutil "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"

	"cloud.google.com/go/firestore"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type itemDocument struct {
	ItemStatus         string    `firestore:"itemStatus"`
	SourceRepositoryID string    `firestore:"sourceRepositoryId"`
	SchemaVersion      int64     `firestore:"schemaVersion"`
	ID                 string    `firestore:"id"`
	ProjectID          string    `firestore:"projectId"`
	SourceType         string    `firestore:"sourceType"`
	SourceID           string    `firestore:"sourceId"`
	CreatedBy          string    `firestore:"createdBy"`
	CreatedAt          time.Time `firestore:"createdAt"`
}

func newItemDocument(projectID, id, actor string, at time.Time, ref projectDomainEntity.Reference) itemDocument {
	return itemDocument{
		SchemaVersion: 2, ProjectID: projectID, ID: id, ItemStatus: projectDomainEntity.InitialItemStatus,
		SourceRepositoryID: ref.SourceRepositoryID, SourceType: ref.SourceType, SourceID: ref.SourceID,
		CreatedBy: actor, CreatedAt: at,
	}
}

func (s *Store) sourceIssue(tx *firestore.Transaction, actor string, source projectDomainEntity.Source, id string) (projectDomainEntity.Item, error) {
	if err := s.checkSourceRepository(tx, actor, source); err != nil {
		return projectDomainEntity.Item{}, err
	}
	return s.readIssue(tx, source.ID, id)
}

func (s *Store) readIssue(tx *firestore.Transaction, repositoryID, id string) (projectDomainEntity.Item, error) {
	if s.Sources.Issue == nil {
		return projectDomainEntity.Item{}, projectDomainEntity.ErrUnavailable
	}
	title, state, err := s.Sources.Issue(tx, s.channel(), repositoryID, id)
	if status.Code(err) == codes.NotFound {
		return projectDomainEntity.Item{}, projectDomainEntity.ErrInput
	}
	return projectDomainEntity.Item{IssueID: id, Title: title, State: state}, err
}

func decodeItem(snap *firestore.DocumentSnapshot, pid string) (itemDocument, error) {
	var d itemDocument
	if e := snap.DataTo(&d); e != nil {
		return itemDocument{}, e
	}
	ref := itemReference(d)
	if d.ID != snap.Ref.ID || !projectDomainEntity.ValidID(d.ID) || d.ProjectID != pid || d.CreatedBy == "" || d.CreatedAt.IsZero() || !projectDomainEntity.ValidReference(ref) || d.ID != referenceID(pid, ref) {
		return itemDocument{}, projectDomainEntity.ErrUnavailable
	}
	if !projectDomainEntity.ValidItemStatus(d.ItemStatus) || d.SchemaVersion != 2 || !projectDomainEntity.ValidID(d.SourceRepositoryID) {
		return itemDocument{}, projectDomainEntity.ErrUnavailable
	}
	return d, nil
}

func (s *Store) readItem(tx *firestore.Transaction, r projectApplicationPort.Scope, pid string, snap *firestore.DocumentSnapshot) (projectDomainEntity.Item, error) {
	d, e := decodeItem(snap, pid)
	if e != nil {
		return projectDomainEntity.Item{}, e
	}
	if d.SourceRepositoryID != r.SourceRepositoryID || itemReference(d).SourceType != "issue" {
		return projectDomainEntity.Item{}, projectDomainEntity.ErrInput
	}
	i, e := s.sourceIssue(tx, r.Actor, projectDomainEntity.Source{ID: r.SourceRepositoryID, OwnerType: r.OwnerType, OwnerID: r.OwnerID}, d.SourceID)
	if e != nil {
		return projectDomainEntity.Item{}, e
	}
	i.ID = d.ID
	return i, nil
}

func requireProjectLink(tx *firestore.Transaction, project *firestore.DocumentRef, sourceID string) error {
	_, err := tx.Get(project.Collection("linkedRepositories").Doc(sourceID))
	if status.Code(err) == codes.NotFound {
		return projectDomainEntity.ErrSourceUnavailable
	}
	return err
}

func (s *Store) Progress(ctx context.Context, r projectApplicationPort.Scope, result *projectDomainEntity.Project) (err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	r.SourceRepositoryID = result.DefaultRepositoryID
	parent := s.ownerDoc(r.OwnerType, r.OwnerID)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, e := tx.Get(parent.Collection("projects").Doc(result.ID))
		if _, e = s.readProject(tx, snap, e, r); e != nil {
			return e
		}
		if e := requireProjectLink(tx, parent.Collection("projects").Doc(result.ID), r.SourceRepositoryID); e != nil {
			return e
		}
		source := projectDomainEntity.Source{ID: r.SourceRepositoryID, OwnerType: r.OwnerType, OwnerID: r.OwnerID}
		if err := s.checkSourceRepository(tx, r.Actor, source); err != nil {
			if errors.Is(err, projectcontract.ErrNotFound) {
				return projectDomainEntity.ErrSourceUnavailable
			}
			return err
		}
		result.IssueCount = 0
		result.CompletedIssueCount = 0
		snaps, e := tx.Documents(parent.Collection("projects").Doc(result.ID).Collection("items")).GetAll()
		if e != nil {
			return e
		}
		for _, snap := range snaps {
			d, e := decodeItem(snap, result.ID)
			if e != nil {
				return e
			}
			if d.SourceRepositoryID != r.SourceRepositoryID || itemReference(d).SourceType != "issue" {
				continue
			}
			i, e := s.readIssue(tx, source.ID, d.SourceID)
			if e != nil {
				if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) || status.Code(e) == codes.Canceled || status.Code(e) == codes.DeadlineExceeded {
					return e
				}
				return projectDomainEntity.ErrSourceUnavailable
			}
			result.IssueCount++
			if i.State == "completed" {
				result.CompletedIssueCount++
			}
		}
		return nil
	}, firestore.ReadOnly)
}

func (s *Store) ListItems(ctx context.Context, r projectApplicationPort.Scope, actor, pid, token string) (result projectDomainEntity.ItemPage, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	result.Items = []projectDomainEntity.Item{}
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
	}
	scope := []string{s.ChannelID, r.OwnerType, r.OwnerID, actor, pid}
	root := s.ownerDoc(r.OwnerType, r.OwnerID)
	parent := root.Collection("projects").Doc(pid)
	q, e := applyListCursor(parent.Collection("items").Where("sourceRepositoryId", "==", r.SourceRepositoryID).Where("sourceType", "==", "issue").OrderBy(firestore.DocumentID, firestore.Asc), token, scope)
	if e != nil {
		return result, e
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = projectDomainEntity.ItemPage{Items: []projectDomainEntity.Item{}}
		snap, e := tx.Get(parent)
		if _, e := s.readProject(tx, snap, e, r); e != nil {
			return e
		}
		if e := requireProjectLink(tx, parent, r.SourceRepositoryID); e != nil {
			return e
		}
		if e := s.checkSourceRepository(tx, actor, projectDomainEntity.Source{ID: r.SourceRepositoryID, OwnerType: r.OwnerType, OwnerID: r.OwnerID}); e != nil {
			return e
		}
		snaps, e := tx.Documents(q.Limit(21)).GetAll()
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
			if d.SourceRepositoryID != r.SourceRepositoryID || itemReference(d).SourceType != "issue" {
				continue
			}
			i, e := s.readItem(tx, r, pid, snap)
			if e != nil {
				return e
			}
			result.Items = append(result.Items, i)
		}
		if more {
			result.NextCursor = firestorekey.EncodeCursor(scope, snaps[len(snaps)-1].Ref.ID)
		}
		return nil
	}, firestore.ReadOnly)
	if err != nil {
		return projectDomainEntity.ItemPage{}, err
	}
	return result, nil
}

func (s *Store) ChangeItem(ctx context.Context, r projectApplicationPort.Scope, actor, pid, target string, add bool, version int64) (result projectDomainEntity.Project, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
	}
	root := s.ownerDoc(r.OwnerType, r.OwnerID)
	parent := root.Collection("projects").Doc(pid)
	itemID := target
	if add {
		itemID = referenceID(pid, projectDomainEntity.Reference{SourceRepositoryID: r.SourceRepositoryID, SourceID: target, SourceType: "issue"})
	}
	ref := parent.Collection("items").Doc(itemID)
	now := time.Now().UTC().Truncate(time.Microsecond)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, e := tx.Get(parent)
		current, e := s.readProject(tx, snap, e, r)
		if e != nil {
			return e
		}
		if e := projectDomainEntity.CheckUpdate(current, actor, version); e != nil {
			return e
		}
		if e := requireProjectLink(tx, parent, r.SourceRepositoryID); e != nil {
			return e
		}
		item, e := tx.Get(ref)
		exists := e == nil
		if e != nil && status.Code(e) != codes.NotFound {
			return e
		}
		if exists {
			if _, e := s.readItem(tx, r, pid, item); e != nil {
				return e
			}
		}
		if add {
			if _, e := s.sourceIssue(tx, r.Actor, projectDomainEntity.Source{ID: r.SourceRepositoryID, OwnerType: r.OwnerType, OwnerID: r.OwnerID}, target); e != nil {
				return e
			}
		}
		if exists == add {
			return nil
		}
		if current.Version >= projectDomainEntity.MaxVersion {
			return projectDomainEntity.ErrConflict
		}
		updated := current
		updated.Version++
		if add {
			if e := tx.Create(ref, newItemDocument(pid, itemID, actor, now, projectDomainEntity.Reference{SourceRepositoryID: r.SourceRepositoryID, SourceType: "issue", SourceID: target})); e != nil {
				return e
			}
		} else {
			if e := tx.Delete(ref); e != nil {
				return e
			}
		}
		action := "remove_item"
		if add {
			action = "add_item"
		}
		return writeProjectChange(tx, parent, current, updated, actor, action)
	})
	if err != nil {
		return result, err
	}
	return writeoutcome.AfterCommit(s.Get(ctx, r, pid))
}
