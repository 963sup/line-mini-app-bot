package firestore

import (
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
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
)

type itemDocument struct {
	Archived           bool      `firestore:"archived,omitempty"`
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

func requireProjectLink(tx *firestore.Transaction, project *firestore.DocumentRef, sourceID string) error {
	_, err := tx.Get(project.Collection("linkedRepositories").Doc(sourceID))
	if status.Code(err) == codes.NotFound {
		return projectDomainEntity.ErrSourceUnavailable
	}
	return err
}

func (s *Store) CheckDefaultSource(ctx context.Context, r projectApplicationPort.Scope, result *projectDomainEntity.Project) (err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	r.DefaultRepositoryID = result.DefaultRepositoryID
	parent := s.ownerDoc(r.OwnerType, r.OwnerID)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, e := tx.Get(parent.Collection("projects").Doc(result.ID))
		if _, e = s.readProject(tx, snap, e, r); e != nil {
			return e
		}
		if e := requireProjectLink(tx, parent.Collection("projects").Doc(result.ID), r.DefaultRepositoryID); e != nil {
			return e
		}
		source := projectDomainEntity.Source{ID: r.DefaultRepositoryID, OwnerType: r.OwnerType, OwnerID: r.OwnerID}
		if err := s.checkSourceRepository(tx, r.Actor, source); err != nil {
			if errors.Is(err, projectcontract.ErrNotFound) {
				return projectDomainEntity.ErrSourceUnavailable
			}
			return err
		}
		return nil
	}, firestore.ReadOnly)
}
