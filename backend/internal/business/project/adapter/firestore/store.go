package firestore

import (
	authorizationapp "github.com/963sup/line-mini-app-bot/internal/business/authorization/application"
	projectApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/project/application/dto"
	projectApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/project/application/port"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/domain/entity"
)

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"

	firestoreutil "github.com/963sup/line-mini-app-bot/internal/platform/firestore"

	"cloud.google.com/go/firestore"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

type (
	SourceReaders struct {
		RepositoryAccess func(*firestore.Transaction, string, string, string, string) (bool, error)
		Issue            func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, string, error)
		Discussion       func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
		Object           func(*firestore.Transaction, *firestore.DocumentRef, string, string) (objectentity.ReferenceSnapshot, error)
	}
	Store struct {
		Sources             SourceReaders
		OrganizationVisible func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
		Client              *firestore.Client
		ChannelID           string
	}
	projectDocument struct {
		Settings      projectDomainEntity.Settings `firestore:"settings"`
		SchemaVersion int64                        `firestore:"schemaVersion"`
		ID            string                       `firestore:"id"`

		OwnerID             string    `firestore:"ownerId"`
		DefaultRepositoryID string    `firestore:"defaultRepositoryId"`
		Title               string    `firestore:"title"`
		Body                string    `firestore:"body"`
		CreatorID           string    `firestore:"creatorId"`
		Version             int64     `firestore:"version"`
		CreatedAt           time.Time `firestore:"createdAt"`
		UpdatedAt           time.Time `firestore:"updatedAt"`
	}
)

func encodeProject(i projectDomainEntity.Project) projectDocument {
	return projectDocument{Settings: i.Settings, SchemaVersion: 1, ID: i.ID, OwnerID: i.OwnerID, DefaultRepositoryID: i.DefaultRepositoryID, Title: i.Title, Body: i.Body, CreatorID: i.CreatorID, Version: i.Version, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt}
}

func (d projectDocument) belongsTo(scope projectApplicationPort.Scope) bool {
	return projectDomainEntity.ValidTypedOwner(scope.OwnerType, d.OwnerID) && d.OwnerID == scope.OwnerID && (d.DefaultRepositoryID == "" || projectDomainEntity.ValidID(d.DefaultRepositoryID))
}

func decodeProject(snap *firestore.DocumentSnapshot, err error, scope projectApplicationPort.Scope) (projectDomainEntity.Project, error) {
	if status.Code(err) == codes.NotFound {
		return projectDomainEntity.Project{}, projectDomainEntity.ErrNotFound
	}
	if err != nil {
		return projectDomainEntity.Project{}, err
	}
	var d projectDocument
	if e := snap.DataTo(&d); e != nil {
		return projectDomainEntity.Project{}, e
	}
	c, e := projectDomainEntity.Normalize(projectDomainEntity.Content{Title: d.Title, Body: d.Body})
	if e != nil || d.SchemaVersion != 1 || d.ID != snap.Ref.ID || !projectDomainEntity.ValidID(d.ID) || !d.belongsTo(scope) || c.Title != d.Title || c.Body != d.Body || d.CreatorID == "" || d.Version < 1 || d.Version > projectDomainEntity.MaxVersion || d.CreatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) {
		return projectDomainEntity.Project{}, projectDomainEntity.ErrUnavailable
	}
	return projectDomainEntity.Project{Settings: d.Settings, ID: d.ID, DefaultRepositoryID: d.DefaultRepositoryID, OwnerID: d.OwnerID, Title: d.Title, Body: d.Body, CreatorID: d.CreatorID, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}, nil
}

func (s *Store) ownerDoc(kind, id string) *firestore.DocumentRef {
	collection := "users"
	if kind == "organization" {
		collection = "organizations"
	}
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection(collection).Doc(id)
}

func (s *Store) channel() *firestore.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID)
}

func (s *Store) ready() bool { return s != nil && s.Client != nil && s.ChannelID != "" }
func (s *Store) AuthorizeOrganization(ctx context.Context, actor, owner string) error {
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return s.checkProjectOwner(tx, projectApplicationPort.Scope{OwnerType: "organization", OwnerID: owner, Actor: actor}, s.ownerDoc("organization", owner))
	})
}

func (s *Store) checkProjectOwner(tx *firestore.Transaction, r projectApplicationPort.Scope, parent *firestore.DocumentRef) error {
	scope := authorizationapp.OwnerScope{OwnerID: r.OwnerID}
	denied := projectDomainEntity.ErrNotFound
	switch {
	case r.OwnerType == "user" && projectDomainEntity.ValidTypedOwner(r.OwnerType, r.OwnerID):
		scope.Type = authorizationapp.Personal
		denied = projectDomainEntity.ErrForbidden
	case r.OwnerType == "organization" && projectDomainEntity.ValidTypedOwner("organization", r.OwnerID):
		scope.Type = authorizationapp.Organization
	default:
		return denied
	}
	allowed, err := scope.Participates(r.Actor, func(id, actor string) (bool, error) {
		if s.OrganizationVisible == nil {
			return false, projectDomainEntity.ErrUnavailable
		}
		return s.OrganizationVisible(tx, parent.Parent.Parent, id, actor)
	})
	if status.Code(err) == codes.NotFound || err == nil && !allowed {
		return denied
	}
	return err
}

func applyListCursor(q firestore.Query, token string, scope any) (firestore.Query, error) {
	if token != "" {
		last, ok := firestorekey.DecodeCursor(token, scope)
		if !ok || !projectDomainEntity.ValidID(last) {
			return q, projectDomainEntity.ErrInput
		}
		q = q.StartAfter(last)
	}
	return q.Limit(21), nil
}

// CheckReference validates project visibility in the transaction that records its use.
func (s *Store) CheckReference(tx *firestore.Transaction, actor, ownerType, ownerID, id string) error {
	if !projectDomainEntity.ValidTypedOwner(ownerType, ownerID) || !projectDomainEntity.ValidID(id) {
		return projectDomainEntity.ErrNotFound
	}
	scope := projectApplicationPort.Scope{OwnerType: ownerType, OwnerID: ownerID, Actor: actor}
	parent := s.ownerDoc(ownerType, ownerID)
	if err := s.checkProjectOwner(tx, scope, parent); err != nil {
		return err
	}
	snap, err := tx.Get(parent.Collection("projects").Doc(id))
	_, err = decodeProject(snap, err, scope)
	return err
}

func (s *Store) Get(ctx context.Context, r projectApplicationPort.Scope, id string) (result projectDomainEntity.Project, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
	}
	parent := s.ownerDoc(r.OwnerType, r.OwnerID)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.checkProjectOwner(tx, r, parent); err != nil {
			return err
		}
		snap, e := tx.Get(parent.Collection("projects").Doc(id))
		result, e = decodeProject(snap, e, r)
		if e != nil {
			return e
		}
		links, e := tx.Documents(snap.Ref.Collection("linkedRepositories").Select()).GetAll()
		if e != nil {
			return e
		}
		result.LinkedRepositoryIDs = make([]string, 0, len(links))
		for _, link := range links {
			result.LinkedRepositoryIDs = append(result.LinkedRepositoryIDs, link.Ref.ID)
		}
		return nil
	}, firestore.ReadOnly)
	if err != nil {
		return projectDomainEntity.Project{}, err
	}
	return result, nil
}

func (s *Store) List(ctx context.Context, r projectApplicationPort.Scope, actor, token string) (result projectApplicationDto.Page, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	result.Items = []projectDomainEntity.Project{}
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
	}
	parent := s.ownerDoc(r.OwnerType, r.OwnerID)
	scope := []string{s.ChannelID, r.OwnerType, r.OwnerID, actor}
	q, e := applyListCursor(parent.Collection("projects").OrderBy(firestore.DocumentID, firestore.Asc), token, scope)
	if e != nil {
		return result, e
	}
	var snaps []*firestore.DocumentSnapshot
	e = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if actor != r.Actor {
			return projectDomainEntity.ErrForbidden
		}
		if err := s.checkProjectOwner(tx, r, parent); err != nil {
			return err
		}
		var err error
		snaps, err = tx.Documents(q).GetAll()
		return err
	}, firestore.ReadOnly)
	if e != nil {
		return result, e
	}
	more := len(snaps) > 20
	if more {
		snaps = snaps[:20]
	}
	for _, snap := range snaps {
		i, e := decodeProject(snap, nil, projectApplicationPort.Scope{OwnerType: r.OwnerType, OwnerID: r.OwnerID})
		if e != nil {
			return projectApplicationDto.Page{}, e
		}
		result.Items = append(result.Items, i)
	}
	if more {
		result.NextCursor = firestorekey.EncodeCursor(scope, snaps[len(snaps)-1].Ref.ID)
	}
	return result, nil
}

type projectReceipt struct {
	ID            string `firestore:"id"`
	PayloadHash   string `firestore:"payloadHash"`
	SchemaVersion int64  `firestore:"schemaVersion"`
}

func (s *Store) Create(ctx context.Context, r projectApplicationPort.Scope, actor, key string, c projectDomainEntity.Content) (result projectDomainEntity.Project, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
	}
	var random [16]byte
	if _, e := rand.Read(random[:]); e != nil {
		return result, e
	}
	id := hex.EncodeToString(random[:])
	now := time.Now().UTC().Truncate(time.Microsecond)
	payload := firestorekey.JSONDigest(struct {
		Version int    `json:"version"`
		Title   string `json:"title"`
		Body    string `json:"body"`
	}{1, c.Title, c.Body})
	if c.CopyProjectID != "" {
		payload = firestorekey.JSONDigest([]string{payload, c.CopyOwnerType, c.CopyOwnerID, c.CopyProjectID})
	}
	parent := s.ownerDoc(r.OwnerType, r.OwnerID)
	creationScope := r.SourceRepositoryID
	if creationScope == "" {
		creationScope = "without-source"
	}
	receipt := parent.Collection("projectCreationScopes").Doc(creationScope).Collection("receipts").Doc(firestorekey.JSONDigest([]string{actor, key}))
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if e := s.checkProjectOwner(tx, r, parent); e != nil {
			return e
		}
		if r.SourceRepositoryID != "" {
			if e := s.checkSourceRepository(tx, r.Actor, projectDomainEntity.Source{ID: r.SourceRepositoryID, OwnerType: r.OwnerType, OwnerID: r.OwnerID}); e != nil {
				return e
			}
		}
		snap, e := tx.Get(receipt)
		if e == nil {
			var d projectReceipt
			if e := snap.DataTo(&d); e != nil {
				return e
			}
			if d.SchemaVersion != 1 || !projectDomainEntity.ValidID(d.ID) {
				return projectDomainEntity.ErrUnavailable
			}
			if d.PayloadHash != payload {
				return projectDomainEntity.ErrCreationConflict
			}
			id = d.ID
			return nil
		}
		if status.Code(e) != codes.NotFound {
			return e
		}
		var settings projectDomainEntity.Settings
		if c.CopyProjectID != "" {
			sourceOwner := s.ownerDoc(c.CopyOwnerType, c.CopyOwnerID)
			sourceScope := projectApplicationPort.Scope{OwnerType: c.CopyOwnerType, OwnerID: c.CopyOwnerID, Actor: actor}
			if err := s.checkProjectOwner(tx, sourceScope, sourceOwner); err != nil {
				if errors.Is(err, projectDomainEntity.ErrForbidden) {
					return projectDomainEntity.ErrNotFound
				}
				return err
			}
			sourceProject := sourceOwner.Collection("projects").Doc(c.CopyProjectID)
			snapshot, err := tx.Get(sourceProject)
			source, err := decodeProject(snapshot, err, sourceScope)
			if err != nil {
				return err
			}
			settings = source.Settings
		}
		i := projectDomainEntity.Project{ID: id, DefaultRepositoryID: r.SourceRepositoryID, OwnerID: r.OwnerID, Title: c.Title, Body: c.Body, CreatorID: actor, Version: 1, CreatedAt: now, UpdatedAt: now}
		i.Settings = settings
		if e := tx.Create(parent.Collection("projects").Doc(id), encodeProject(i)); e != nil {
			return e
		}
		if r.SourceRepositoryID != "" {
			if e := tx.Create(parent.Collection("projects").Doc(id).Collection("linkedRepositories").Doc(r.SourceRepositoryID), map[string]string{"repositoryId": r.SourceRepositoryID}); e != nil {
				return e
			}
		}
		return tx.Create(receipt, projectReceipt{id, payload, 1})
	})
	if err != nil {
		return result, err
	}
	return s.Get(ctx, r, id)
}

type projectChange struct {
	ActorID string    `firestore:"actorId"`
	Version int64     `firestore:"version"`
	At      time.Time `firestore:"at"`
	Action  string    `firestore:"action"`
}

func writeProjectChange(tx *firestore.Transaction, ref *firestore.DocumentRef, current, result projectDomainEntity.Project, actor, action string) error {
	if result.Version == current.Version {
		return nil
	}
	result.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if result.UpdatedAt.Before(current.UpdatedAt) {
		result.UpdatedAt = current.UpdatedAt
	}
	if e := tx.Set(ref, encodeProject(result)); e != nil {
		return e
	}
	return tx.Create(ref.Collection("changes").Doc(strconv.FormatInt(result.Version, 10)), projectChange{actor, result.Version, result.UpdatedAt, action})
}

func (s *Store) RunUpdate(ctx context.Context, r projectApplicationPort.Scope, id string, update func(projectApplicationPort.UpdateWork) error) (result projectDomainEntity.Project, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
	}
	if r.SourceRepositoryID == "" {
		value, e := s.Get(ctx, r, id)
		if e != nil {
			return result, e
		}
		r.SourceRepositoryID = value.DefaultRepositoryID
	}
	parent := s.ownerDoc(r.OwnerType, r.OwnerID)
	ref := parent.Collection("projects").Doc(id)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if e := s.checkProjectOwner(tx, r, parent); e != nil {
			return e
		}
		return update(projectUpdateWork{store: s, tx: tx, ref: ref, scope: r})
	})
	if err != nil {
		return result, err
	}
	return s.Get(ctx, r, id)
}

type projectUpdateWork struct {
	store *Store
	tx    *firestore.Transaction
	ref   *firestore.DocumentRef
	scope projectApplicationPort.Scope
}

func (w projectUpdateWork) Current() (projectDomainEntity.Project, error) {
	snap, err := w.tx.Get(w.ref)
	return decodeProject(snap, err, w.scope)
}

func (w projectUpdateWork) ItemStatus(id string) (string, error) {
	snap, err := w.tx.Get(w.ref.Collection("items").Doc(id))
	if status.Code(err) == codes.NotFound {
		return "", projectDomainEntity.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	doc, err := decodeItem(snap, w.ref.ID)
	if err != nil {
		return "", err
	}
	return itemReference(doc).ItemStatus, nil
}

func (w projectUpdateWork) RepositoryLinked(id string) (bool, error) {
	_, err := w.tx.Get(w.ref.Collection("linkedRepositories").Doc(id))
	if status.Code(err) == codes.NotFound {
		return false, nil
	}
	return err == nil, err
}

func (w projectUpdateWork) CheckLinkSource(id string) error {
	if w.store.Sources.RepositoryAccess == nil {
		return projectDomainEntity.ErrUnavailable
	}
	ok, err := w.store.Sources.RepositoryAccess(w.tx, id, w.scope.SelectedSource.OwnerType, w.scope.SelectedSource.OwnerID, w.scope.Actor)
	if err != nil {
		return err
	}
	if !ok {
		return projectDomainEntity.ErrForbidden
	}
	return nil
}

func (w projectUpdateWork) Save(actor string, previous, updated projectDomainEntity.Project, changes projectApplicationPort.UpdateWrites) error {
	if changes.ItemID != "" {
		item := w.ref.Collection("items").Doc(changes.ItemID)
		if err := w.tx.Update(item, []firestore.Update{{Path: "itemStatus", Value: changes.ItemStatus}}); err != nil {
			return err
		}
	}
	if changes.RepositoryID != "" {
		link := w.ref.Collection("linkedRepositories").Doc(changes.RepositoryID)
		if changes.LinkRepository {
			if err := w.tx.Create(link, map[string]string{"repositoryId": changes.RepositoryID}); err != nil {
				return err
			}
		} else if err := w.tx.Delete(link); err != nil {
			return err
		}
	}
	return writeProjectChange(w.tx, w.ref, previous, updated, actor, "update")
}

func (s *Store) CountRepositoryProjects(tx *firestore.Transaction, kind, ownerID, repositoryID string) (int64, error) {
	if !projectDomainEntity.ValidTypedOwner(kind, ownerID) {
		return 0, nil
	}
	q := s.ownerDoc(kind, ownerID).Collection("projects").Where("defaultRepositoryId", "==", repositoryID).Select("id", "schemaVersion", "ownerId", "defaultRepositoryId")
	rows, err := tx.Documents(q).GetAll()
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		var doc projectDocument
		if err := row.DataTo(&doc); err != nil {
			return 0, err
		}
		if doc.SchemaVersion != 1 || doc.ID != row.Ref.ID || doc.OwnerID != ownerID || doc.DefaultRepositoryID != repositoryID {
			return 0, projectDomainEntity.ErrUnavailable
		}
	}
	return int64(len(rows)), nil
}
