package firestore

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

import (
	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/dto"
	objectport "github.com/963sup/line-mini-app-bot/internal/business/object/internal/application/port"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/entity"
)

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/object/internal/domain/event"
	firestoreutil "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Store struct {
	CheckSpaceAssignment func(*firestore.Transaction, *firestore.DocumentRef, string) error
	AllowsRepository     func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	QueueQuantityEvents  bool
	Client               *firestore.Client
	ChannelID            string
}

var _ objectport.Store = (*Store)(nil)

type document struct {
	TemplateID        string    `firestore:"templateId,omitempty"`
	TemplateNodeID    string    `firestore:"templateNodeId,omitempty"`
	TemplateVersion   int64     `firestore:"templateVersion,omitempty"`
	ParentID          string    `firestore:"parentId,omitempty"`
	SpaceID           string    `firestore:"spaceId,omitempty"`
	CompletedQuantity string    `firestore:"completedQuantity,omitempty"`
	Name              string    `firestore:"name"`
	Description       string    `firestore:"description"`
	Type              string    `firestore:"type"`
	Quantity          string    `firestore:"quantity"`
	Unit              string    `firestore:"unit"`
	SourceDocument    string    `firestore:"sourceDocument"`
	SourceRevision    string    `firestore:"sourceRevision"`
	SourceItemNo      string    `firestore:"sourceItemNo"`
	SourcePages       string    `firestore:"sourcePages"`
	MaterialCode      string    `firestore:"materialCode"`
	SchemaVersion     int64     `firestore:"schemaVersion"`
	ID                string    `firestore:"id"`
	RepositoryID      string    `firestore:"repositoryId"`
	CreatorID         string    `firestore:"creatorId"`
	Status            string    `firestore:"status"`
	Version           int64     `firestore:"version"`
	CreatedAt         time.Time `firestore:"createdAt"`
	UpdatedAt         time.Time `firestore:"updatedAt"`
}

func encode(i objectentity.Object) document {
	return document{TemplateID: i.TemplateID, TemplateNodeID: i.TemplateNodeID, TemplateVersion: i.TemplateVersion, ParentID: i.ParentID, SpaceID: i.SpaceID, CompletedQuantity: i.CompletedQuantity, Name: i.Name, Description: i.Description, Type: i.Type, Quantity: i.Quantity, Unit: i.Unit, SourceDocument: i.SourceDocument, SourceRevision: i.SourceRevision, SourceItemNo: i.SourceItemNo, SourcePages: i.SourcePages, MaterialCode: i.MaterialCode, SchemaVersion: 1, ID: i.ID, RepositoryID: i.RepositoryID, CreatorID: i.CreatorID, Status: i.Status, Version: i.Version, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt}
}

func decode(snap *firestore.DocumentSnapshot, err error, rid string) (objectentity.Object, error) {
	if status.Code(err) == codes.NotFound {
		return objectentity.Object{}, objectentity.ErrNotFound
	}
	if err != nil {
		return objectentity.Object{}, err
	}
	var d document
	if e := snap.DataTo(&d); e != nil {
		return objectentity.Object{}, e
	}
	raw := objectentity.Content{ParentID: d.ParentID, SpaceID: d.SpaceID, CompletedQuantity: d.CompletedQuantity, Name: d.Name, Description: d.Description, Type: d.Type, Quantity: d.Quantity, Unit: d.Unit, SourceDocument: d.SourceDocument, SourceRevision: d.SourceRevision, SourceItemNo: d.SourceItemNo, SourcePages: d.SourcePages, MaterialCode: d.MaterialCode}
	c, e := objectentity.Normalize(raw)
	if e != nil || c != raw || d.SchemaVersion != 1 || d.ID == d.ParentID || d.ID != snap.Ref.ID || !objectentity.ValidID(d.ID) || d.RepositoryID != rid || d.CreatorID == "" || d.Version < 1 || d.Version > repository.MaxResourceNumber || d.CreatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) {
		return objectentity.Object{}, objectentity.ErrUnavailable
	}
	if !storedProgressValid(c, d.Status) {
		return objectentity.Object{}, objectentity.ErrUnavailable
	}
	return objectentity.Object{TemplateID: d.TemplateID, TemplateNodeID: d.TemplateNodeID, TemplateVersion: d.TemplateVersion, Content: c, ID: d.ID, RepositoryID: d.RepositoryID, CreatorID: d.CreatorID, Status: d.Status, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}, nil
}
func (s *Store) ready() bool { return s != nil && s.Client != nil && s.ChannelID != "" }
func (s *Store) repositoryRef(id string) *firestore.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("repositories").Doc(id)
}

func normalizeStoreError(e error) error {
	if e == nil {
		return nil
	}
	for _, v := range []error{objectentity.ErrProgressRemoval, objectentity.ErrInput, objectentity.ErrNotFound, objectentity.ErrForbidden, objectentity.ErrConflict, objectentity.ErrCreationConflict, objectentity.ErrUnavailable, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(e, v) {
			return e
		}
	}
	return firestoreutil.NormalizeContextError(e)
}

func (s *Store) Get(ctx context.Context, r repository.ContentScope, actor, id string) (result objectentity.Object, err error) {
	defer func() { err = normalizeStoreError(err) }()
	if !s.ready() {
		return result, objectentity.ErrUnavailable
	}
	err = s.readRepository(ctx, r, actor, func(tx *firestore.Transaction) error {
		snap, e := tx.Get(s.repositoryRef(r.ID).Collection("objects").Doc(id))
		result, e = decode(snap, e, r.ID)
		if e != nil || !objectentity.CanEdit(result, actor) {
			return e
		}
		result.ViewerCanEdit, e = s.AllowsRepository(tx, r.ID, r.OwnerID, actor, auth.WriteRepositoryContent)
		return e
	})
	if err != nil {
		return objectentity.Object{}, err
	}
	return result, nil
}

type cursor struct{ Scope, ID string }

func (s *Store) List(ctx context.Context, r repository.ContentScope, actor, token string, parent ...string) (result objectdto.Page, err error) {
	defer func() { err = normalizeStoreError(err) }()
	result.Items = []objectentity.Object{}
	if !s.ready() {
		return result, objectentity.ErrUnavailable
	}
	scopeParts := []string{s.ChannelID, r.ID, actor}
	if len(parent) > 0 && parent[0] != "" {
		scopeParts = append(scopeParts, parent[0])
	}
	scope := firestorekey.JSONDigest(scopeParts)
	c := cursor{}
	if token != "" {
		b, e := base64.RawURLEncoding.DecodeString(token)
		if e != nil || json.Unmarshal(b, &c) != nil || c.Scope != scope || !objectentity.ValidID(c.ID) {
			return result, objectentity.ErrInput
		}
	}
	q := s.repositoryRef(r.ID).Collection("objects").OrderBy(firestore.DocumentID, firestore.Asc)
	if len(parent) > 0 && parent[0] != "" {
		q = q.Where("parentId", "==", parent[0])
	}
	if c.ID != "" {
		q = q.StartAfter(c.ID)
	}
	var docs []*firestore.DocumentSnapshot
	var writable bool
	e := s.readRepository(ctx, r, actor, func(tx *firestore.Transaction) error {
		var err error
		writable, err = s.AllowsRepository(tx, r.ID, r.OwnerID, actor, auth.WriteRepositoryContent)
		if err != nil {
			return err
		}
		docs, err = tx.Documents(q.Limit(21)).GetAll()
		return err
	})
	if e != nil {
		return result, e
	}
	more := len(docs) > 20
	if more {
		docs = docs[:20]
	}
	for _, snap := range docs {
		i, e := decode(snap, nil, r.ID)
		if e != nil {
			return objectdto.Page{}, e
		}
		i.ViewerCanEdit = writable && objectentity.CanEdit(i, actor)
		result.Items = append(result.Items, i)
		c = cursor{scope, i.ID}
	}
	if more {
		b, _ := json.Marshal(c)
		result.NextCursor = base64.RawURLEncoding.EncodeToString(b)
	}
	return result, nil
}

func (s *Store) requireRepositoryWriteAccess(tx *firestore.Transaction, r repository.ContentScope, actor string) error {
	return s.requirePermission(tx, r, actor, auth.WriteRepositoryContent)
}

func (s *Store) readRepository(ctx context.Context, r repository.ContentScope, actor string, read func(*firestore.Transaction) error) error {
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.requirePermission(tx, r, actor, auth.ViewRepository); err != nil {
			return err
		}
		return read(tx)
	}, firestore.ReadOnly)
}

func (s *Store) requirePermission(tx *firestore.Transaction, r repository.ContentScope, actor string, permission auth.RepositoryPermission) error {
	if s.AllowsRepository == nil {
		return objectentity.ErrUnavailable
	}
	allowed, err := s.AllowsRepository(tx, r.ID, r.OwnerID, actor, permission)
	if err != nil {
		return err
	}
	if !allowed {
		return objectentity.ErrNotFound
	}
	return nil
}

type receipt struct {
	SchemaVersion int64  `firestore:"schemaVersion"`
	ID            string `firestore:"id"`
	PayloadHash   string `firestore:"payloadHash"`
}

func (s *Store) Create(ctx context.Context, r repository.ContentScope, actor, key string, c objectentity.Content) (result objectentity.Object, err error) {
	defer func() { err = normalizeStoreError(err) }()
	if !s.ready() {
		return result, objectentity.ErrUnavailable
	}
	var random [16]byte
	if _, e := rand.Read(random[:]); e != nil {
		return result, e
	}
	id := hex.EncodeToString(random[:])
	now := time.Now().UTC().Truncate(time.Microsecond)
	parent := s.repositoryRef(r.ID)
	ref := parent.Collection("objects").Doc(id)
	// Unnumbered Object receipts use their own namespace; no counter or number allocation.
	rec := parent.Collection("objectCreationReceipts").Doc(firestorekey.JSONDigest([]string{actor, key}))
	payload := creationHash(c)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = objectentity.Object{}
		if e := s.requireRepositoryWriteAccess(tx, r, actor); e != nil {
			return e
		}
		if e := s.validateSpace(tx, parent, r.ID, c.SpaceID); e != nil {
			return e
		}
		prior, e := tx.Get(rec)
		if e == nil {
			var old receipt
			if e = prior.DataTo(&old); e != nil {
				return e
			}
			if old.SchemaVersion != 1 || !objectentity.ValidID(old.ID) || len(old.PayloadHash) != 64 {
				return objectentity.ErrUnavailable
			}
			if old.PayloadHash != payload {
				return objectentity.ErrCreationConflict
			}
			snap, e := tx.Get(parent.Collection("objects").Doc(old.ID))
			result, e = decode(snap, e, r.ID)
			if e == nil && result.CreatorID != actor {
				return objectentity.ErrUnavailable
			}
			return e
		}
		if status.Code(e) != codes.NotFound {
			return e
		}
		// Parent links are immutable and only point to existing objects in this repository.
		if c.ParentID != "" {
			snap, parentErr := tx.Get(parent.Collection("objects").Doc(c.ParentID))
			if _, parentErr = decode(snap, parentErr, r.ID); parentErr != nil {
				return parentErr
			}
		}
		result, e = objectentity.New(id, r.ID, actor, c, now)
		if e != nil {
			return e
		}
		if e = tx.Create(ref, encode(result)); e != nil {
			return e
		}
		return tx.Create(rec, receipt{1, id, payload})
	})
	if err != nil {
		return objectentity.Object{}, err
	}
	return result, nil
}

func (s *Store) Update(ctx context.Context, r repository.ContentScope, actor, id string, u objectentity.Update) (result objectentity.Object, err error) {
	defer func() { err = normalizeStoreError(err) }()
	if !s.ready() {
		return result, objectentity.ErrUnavailable
	}
	parent := s.repositoryRef(r.ID)
	ref := parent.Collection("objects").Doc(id)
	now := time.Now().UTC().Truncate(time.Microsecond)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = objectentity.Object{}
		if e := s.requireRepositoryWriteAccess(tx, r, actor); e != nil {
			return e
		}
		snap, e := tx.Get(ref)
		current, e := decode(snap, e, r.ID)
		if e != nil {
			return e
		}
		result, e = objectentity.ApplyUpdate(current, actor, u)
		if e != nil {
			return e
		}
		if e := s.validateSpace(tx, parent, r.ID, result.SpaceID); e != nil {
			return e
		}
		if result.Version == current.Version {
			return nil
		}
		result.UpdatedAt = now
		if !result.UpdatedAt.After(current.UpdatedAt) {
			result.UpdatedAt = current.UpdatedAt.Add(time.Microsecond)
		}
		if e = tx.Set(ref, encode(result)); e != nil {
			return e
		}
		if change, changed := event.QuantityChange(current.Quantity, current.Unit, result.Quantity, result.Unit); changed && s.QueueQuantityEvents {
			revision := event.Revision{OccurredAt: result.UpdatedAt.UTC().Format(time.RFC3339Nano), ChannelID: s.ChannelID, RepositoryID: r.ID, ObjectID: id, Version: result.Version, Change: change}
			if err := tx.Create(s.quantityOutbox().Doc(quantityEventID(revision)), revision); err != nil {
				return err
			}
		}
		return tx.Create(ref.Collection("changes").Doc(strconv.FormatInt(result.Version, 10)), map[string]any{"actorId": actor, "actorName": u.ActorDisplayName, "version": result.Version, "at": result.UpdatedAt, "before": encode(current), "after": encode(result)})
	})
	if err != nil {
		return objectentity.Object{}, err
	}
	return result, nil
}

// validateSpace reads only below the current channel/repository parent. Business
// Space membership never grants permission independently of the Repository.
func (s *Store) validateSpace(tx *firestore.Transaction, parent *firestore.DocumentRef, rid, id string) error {
	if id == "" {
		return nil
	}
	if !repository.ValidResourceID(id) {
		return objectentity.ErrInput
	}
	if s.CheckSpaceAssignment == nil {
		return objectentity.ErrUnavailable
	}
	err := s.CheckSpaceAssignment(tx, parent, id)
	if status.Code(err) == codes.NotFound {
		return objectentity.ErrInput
	}
	if err != nil {
		return err
	}
	if parent.ID != rid {
		return objectentity.ErrInput
	}
	return nil
}

// Preserve immutable v1 receipts for every legacy input; progress uses a new intent shape.
func creationHash(c objectentity.Content) string {
	if c.ParentID != "" {
		parentID := c.ParentID
		c.ParentID = ""
		return firestorekey.JSONDigest(struct {
			Version               int
			ContentHash, ParentID string
		}{4, creationHash(c), parentID})
	}
	if c.SpaceID != "" {
		spaceID := c.SpaceID
		c.SpaceID = ""
		return firestorekey.JSONDigest(struct {
			Version              int
			ContentHash, SpaceID string
		}{3, creationHash(c), spaceID})
	}
	type legacyContent struct{ Name, Description, Type, Quantity, Unit, SourceDocument, SourceRevision, SourceItemNo, SourcePages, MaterialCode string }
	old := legacyContent{c.Name, c.Description, c.Type, c.Quantity, c.Unit, c.SourceDocument, c.SourceRevision, c.SourceItemNo, c.SourcePages, c.MaterialCode}
	if c.CompletedQuantity == "" || (c.Type == objectentity.TypeWork && c.CompletedQuantity == "0") {
		return firestorekey.JSONDigest(struct {
			Version int
			Content legacyContent
		}{1, old})
	}
	return firestorekey.JSONDigest(struct {
		Version           int
		Content           legacyContent
		CompletedQuantity string
	}{2, old, c.CompletedQuantity})
}

func quantityEventID(rev event.Revision) string {
	return firestorekey.JSONDigest([]string{rev.ChannelID, rev.RepositoryID, rev.ObjectID, strconv.FormatInt(rev.Version, 10)})
}

func (s *Store) quantityOutbox() *firestore.CollectionRef {
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("objectQuantityOutbox")
}

func (s *Store) PendingQuantityEvents(ctx context.Context) ([]event.PendingRevision, error) {
	query := s.quantityOutbox().OrderBy(firestore.DocumentID, firestore.Asc).Limit(50)
	bookmark, err := s.quantityCursor().Get(ctx)
	if err != nil && status.Code(err) != codes.NotFound {
		return nil, err
	}
	page := query
	if err == nil {
		id, err := bookmark.DataAt("lastId")
		if err != nil {
			return nil, err
		}
		page = query.StartAfter(id)
	}
	docs, err := page.Documents(ctx).GetAll()
	if err == nil && bookmark != nil && len(docs) == 0 {
		docs, err = query.Documents(ctx).GetAll()
	}
	if err != nil {
		return nil, err
	}
	pending := make([]event.PendingRevision, 0, len(docs))
	for _, doc := range docs {
		var rev event.Revision
		if err := doc.DataTo(&rev); err != nil || rev.ChannelID != s.ChannelID || doc.Ref.ID != quantityEventID(rev) || rev.Version < 2 || !repository.ValidResourceID(rev.RepositoryID) || !objectentity.ValidID(rev.ObjectID) {
			// Keep malformed records pending and continue the scan past their IDs.
			rev = event.Revision{}
		} else if rev.OccurredAt == "" {
			rev.OccurredAt = doc.CreateTime.UTC().Format(time.RFC3339Nano)
		}
		// Compare server timestamps. The write precondition below rejects this
		// observation if another publisher renews the claim after the scan.
		raw, _ := doc.DataAt("deliveryClaimedAt")
		claimedAt, valid := raw.(time.Time)
		claimed := raw != nil && (!valid || doc.ReadTime.Sub(claimedAt) < time.Minute)
		pending = append(pending, event.PendingRevision{Claimed: claimed, ID: doc.Ref.ID, Revision: rev, StoredAt: doc.UpdateTime})
	}
	return pending, nil
}

// Claim the selected version before external publication. The commit timestamp
// fences acknowledgement; a lost response can be retried with the same event ID.
func (s *Store) ClaimQuantityEvent(ctx context.Context, item event.PendingRevision) (event.PendingRevision, bool, error) {
	if item.Revision.ChannelID != s.ChannelID || item.ID != quantityEventID(item.Revision) || item.StoredAt.IsZero() {
		return item, false, objectentity.ErrInput
	}
	if item.Claimed {
		return item, false, nil
	}
	result, err := s.quantityOutbox().Doc(item.ID).Update(ctx, []firestore.Update{{Path: "deliveryClaimedAt", Value: firestore.ServerTimestamp}}, firestore.LastUpdateTime(item.StoredAt))
	if status.Code(err) == codes.FailedPrecondition || status.Code(err) == codes.NotFound {
		return item, false, nil
	}
	if err != nil {
		return item, false, err
	}
	item.StoredAt = result.UpdateTime
	return item, true, nil
}

func (s *Store) AcknowledgeQuantityEvent(ctx context.Context, item event.PendingRevision) error {
	if item.Revision.ChannelID != s.ChannelID || item.ID != quantityEventID(item.Revision) || item.StoredAt.IsZero() {
		return objectentity.ErrInput
	}
	_, err := s.quantityOutbox().Doc(item.ID).Delete(ctx, firestore.LastUpdateTime(item.StoredAt))
	if status.Code(err) == codes.NotFound {
		return nil
	}
	return err
}

func (s *Store) quantityCursor() *firestore.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("deliveryCursors").Doc("objectQuantity")
}

func (s *Store) MarkQuantityEventAttempt(ctx context.Context, id string) error {
	_, err := s.quantityCursor().Set(ctx, map[string]any{"lastId": id})
	return err
}

// ReferenceName snapshots the Object name in the transaction publishing its reference.
func ReferenceName(tx *firestore.Transaction, channel *firestore.DocumentRef, repositoryID, id string) (string, error) {
	snap, err := tx.Get(channel.Collection("repositories").Doc(repositoryID).Collection("objects").Doc(id))
	if err != nil {
		return "", err
	}
	var d document
	if err := snap.DataTo(&d); err != nil {
		return "", err
	}
	if d.ID != id || d.RepositoryID != repositoryID || d.Name == "" {
		return "", status.Error(codes.NotFound, "object reference")
	}
	return d.Name, nil
}

func storedProgressValid(c objectentity.Content, status string) bool {
	if !objectentity.ValidStatus(status) {
		return false
	}
	if c.Type != objectentity.TypeWork || c.CompletedQuantity == "" {
		return true
	}
	derived, err := objectentity.WorkStatus(c.Quantity, c.CompletedQuantity)
	return err == nil && derived == status
}

// ProjectReference reads Object-owned progress and version in the caller's transaction.
func ProjectReference(tx *firestore.Transaction, channel *firestore.DocumentRef, repositoryID, id string) (objectentity.ReferenceSnapshot, error) {
	snap, err := tx.Get(channel.Collection("repositories").Doc(repositoryID).Collection("objects").Doc(id))
	if err != nil {
		return objectentity.ReferenceSnapshot{}, err
	}
	var d document
	if err := snap.DataTo(&d); err != nil {
		return objectentity.ReferenceSnapshot{}, err
	}
	raw := objectentity.Content{Name: d.Name, Type: d.Type, Quantity: d.Quantity, Unit: d.Unit, CompletedQuantity: d.CompletedQuantity}
	normalized, err := objectentity.Normalize(raw)
	if err != nil || normalized != raw || d.SchemaVersion != 1 || d.ID != id || d.RepositoryID != repositoryID || !storedProgressValid(normalized, d.Status) {
		return objectentity.ReferenceSnapshot{}, objectentity.ErrUnavailable
	}
	return objectentity.ReferenceSnapshot{Name: normalized.Name, Type: normalized.Type, Quantity: normalized.Quantity, Unit: normalized.Unit, CompletedQuantity: normalized.CompletedQuantity, Status: d.Status, Version: d.Version}, nil
}
