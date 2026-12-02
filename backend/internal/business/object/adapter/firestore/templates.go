package firestore

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strconv"
	"time"

	"cloud.google.com/go/firestore"
	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectport "github.com/963sup/line-mini-app-bot/internal/business/object/application/port"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/service"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/template"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	_ objectport.TemplateStore         = (*Store)(nil)
	_ objectport.PersonalTemplateStore = (*Store)(nil)
)

type templateNodeDocument struct {
	ID          string `firestore:"id"`
	ParentID    string `firestore:"parentId"`
	Name        string `firestore:"name"`
	Description string `firestore:"description"`
	Type        string `firestore:"type"`
	Quantity    string `firestore:"quantity"`
	Unit        string `firestore:"unit"`
}
type templateDocument struct {
	SchemaVersion int64                  `firestore:"schemaVersion"`
	ID            string                 `firestore:"id"`
	RepositoryID  string                 `firestore:"repositoryId"`
	Name          string                 `firestore:"name"`
	CreatorID     string                 `firestore:"creatorId"`
	Version       int64                  `firestore:"version"`
	Nodes         []templateNodeDocument `firestore:"nodes"`
	CreatedAt     time.Time              `firestore:"createdAt"`
}

func templateEncode(t objectdto.Template) templateDocument {
	nodes := make([]templateNodeDocument, len(t.Nodes))
	for i, n := range t.Nodes {
		nodes[i] = templateNodeDocument{n.ID, n.ParentID, n.Name, n.Description, n.Type, n.Quantity, n.Unit}
	}
	return templateDocument{1, t.ID, t.RepositoryID, t.Name, t.CreatorID, t.Version, nodes, t.CreatedAt}
}

func templateDecode(snap *firestore.DocumentSnapshot, err error, rid string) (objectdto.Template, error) {
	if status.Code(err) == codes.NotFound {
		return objectdto.Template{}, objectentity.ErrNotFound
	}
	if err != nil {
		return objectdto.Template{}, err
	}
	var d templateDocument
	if e := snap.DataTo(&d); e != nil {
		return objectdto.Template{}, e
	}
	nodes := make([]template.Node, len(d.Nodes))
	for i, n := range d.Nodes {
		nodes[i] = template.Node{ID: n.ID, ParentID: n.ParentID, Name: n.Name, Description: n.Description, Type: n.Type, Quantity: n.Quantity, Unit: n.Unit}
	}
	raw := service.Definition{Name: d.Name, Nodes: nodes}
	normalized, e := service.NormalizeTemplate(raw)
	if e != nil || !reflect.DeepEqual(raw, normalized) || d.SchemaVersion != 1 || d.Version < 1 || !repositoryentity.ValidID(d.ID) || d.ID != snap.Ref.ID || d.RepositoryID != rid || d.CreatorID == "" || d.CreatedAt.IsZero() {
		return objectdto.Template{}, objectentity.ErrUnavailable
	}
	return objectdto.Template{ID: d.ID, RepositoryID: rid, Name: d.Name, CreatorID: d.CreatorID, Version: d.Version, Nodes: nodes, CreatedAt: d.CreatedAt}, nil
}

func (s *Store) CreateTemplate(ctx context.Context, r repositorydto.ContentScope, actor, key string, in objectdto.TemplateCreation) (result objectdto.Template, err error) {
	return s.createTemplate(ctx, r, actor, key, in)
}

func (s *Store) CreatePersonalTemplate(ctx context.Context, actor, key string, in objectdto.TemplateCreation) (objectdto.Template, error) {
	return s.createTemplate(ctx, repositorydto.ContentScope{}, actor, key, in)
}

func (s *Store) templateParent(rid, actor string) *firestore.DocumentRef {
	if rid != "" {
		return s.repositoryRef(rid)
	}
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("personalObjectTemplateLibraries").Doc(firestorekey.JSONDigest(actor))
}

// Archived snapshots retain the template ID as their document ID for decoding.
func archivedTemplate(ref *firestore.DocumentRef, version int64) *firestore.DocumentRef {
	return ref.Collection("versions").Doc(strconv.FormatInt(version, 10)).Collection("snapshots").Doc(ref.ID)
}

func (s *Store) createTemplate(ctx context.Context, r repositorydto.ContentScope, actor, key string, in objectdto.TemplateCreation) (result objectdto.Template, err error) {
	defer func() { err = normalizeStoreError(err) }()
	if !s.ready() {
		return result, objectentity.ErrUnavailable
	}
	parent := s.templateParent(r.ID, actor)
	ref := parent.Collection("objectTemplates").NewDoc()
	// Match existing Object identity format, rather than Firestore's auto-ID format.
	ref = parent.Collection("objectTemplates").Doc(firestorekey.JSONDigest([]string{ref.ID, actor, key})[:32])
	rec := parent.Collection("objectTemplateCreationReceipts").Doc(firestorekey.JSONDigest([]string{actor, key}))
	if in.TemplateID != "" {
		ref = parent.Collection("objectTemplates").Doc(in.TemplateID)
	}
	// Preserve the v1 creation fingerprint used by existing receipts.
	payload := firestorekey.JSONDigest(struct {
		Name  string
		Nodes []template.Node
	}{in.Name, in.Nodes})
	if in.TemplateID != "" {
		payload = firestorekey.JSONDigest(in)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = objectdto.Template{}
		if r.ID != "" {
			if e := s.requireRepositoryWriteAccess(tx, r, actor); e != nil {
				return e
			}
		}
		old, e := tx.Get(rec)
		if e == nil {
			var receipt receipt
			if e = old.DataTo(&receipt); e != nil {
				return e
			}
			if receipt.SchemaVersion != 1 || !repositoryentity.ValidID(receipt.ID) || len(receipt.PayloadHash) != 64 {
				return objectentity.ErrUnavailable
			}
			if receipt.PayloadHash != payload {
				return objectentity.ErrCreationConflict
			}
			snap, e := tx.Get(parent.Collection("objectTemplates").Doc(receipt.ID))
			result, e = templateDecode(snap, e, r.ID)
			if e == nil && result.Version != in.BaseVersion+1 {
				archived, err := tx.Get(archivedTemplate(snap.Ref, in.BaseVersion+1))
				result, e = templateDecode(archived, err, r.ID)
			}
			if e == nil && result.CreatorID != actor {
				return objectentity.ErrUnavailable
			}
			return e
		}
		if status.Code(e) != codes.NotFound {
			return e
		}
		if template.ValidateTree(in.Nodes) != nil {
			return objectentity.ErrInput
		}
		result = objectdto.Template{ID: ref.ID, RepositoryID: r.ID, Name: in.Name, CreatorID: actor, Version: 1, Nodes: in.Nodes, CreatedAt: now}
		if in.TemplateID != "" {
			snap, err := tx.Get(ref)
			prior, err := templateDecode(snap, err, r.ID)
			if err != nil {
				return err
			}
			if prior.CreatorID != actor {
				return objectentity.ErrNotFound
			}
			if prior.Version != in.BaseVersion {
				return objectentity.ErrConflict
			}
			result.Version = prior.Version + 1
			result.CreatedAt = prior.CreatedAt
			if e = tx.Create(archivedTemplate(ref, prior.Version), templateEncode(prior)); e != nil {
				return e
			}
			e = tx.Set(ref, templateEncode(result))
		} else {
			e = tx.Create(ref, templateEncode(result))
		}
		if e != nil {
			return e
		}
		return tx.Create(rec, receipt{1, ref.ID, payload})
	})
	if err != nil {
		return objectdto.Template{}, err
	}
	return result, nil
}

func (s *Store) GetTemplate(ctx context.Context, r repositorydto.ContentScope, actor, id string) (result objectdto.Template, err error) {
	defer func() { err = normalizeStoreError(err) }()
	if !s.ready() {
		return result, objectentity.ErrUnavailable
	}
	err = s.readRepository(ctx, r, actor, func(tx *firestore.Transaction) error {
		snap, e := tx.Get(s.repositoryRef(r.ID).Collection("objectTemplates").Doc(id))
		result, e = templateDecode(snap, e, r.ID)
		return e
	})
	if err != nil {
		return objectdto.Template{}, err
	}
	return result, nil
}

func (s *Store) ListTemplates(ctx context.Context, r repositorydto.ContentScope, actor, token string) (result objectdto.TemplatePage, err error) {
	if !s.ready() {
		return result, objectentity.ErrUnavailable
	}
	err = s.readRepository(ctx, r, actor, func(tx *firestore.Transaction) error {
		var err error
		result, err = s.listTemplates(r.ID, actor, token, func(q firestore.Query) *firestore.DocumentIterator { return tx.Documents(q) })
		return err
	})
	if err != nil {
		return objectdto.TemplatePage{}, err
	}
	return result, nil
}

func (s *Store) ListPersonalTemplates(ctx context.Context, actor, token string) (objectdto.TemplatePage, error) {
	return s.listTemplates("", actor, token, func(q firestore.Query) *firestore.DocumentIterator { return q.Documents(ctx) })
}

func (s *Store) GetPersonalTemplate(ctx context.Context, actor, id string) (result objectdto.Template, err error) {
	defer func() { err = normalizeStoreError(err) }()
	if !s.ready() || actor == "" {
		return result, objectentity.ErrUnavailable
	}
	snap, err := s.templateParent("", actor).Collection("objectTemplates").Doc(id).Get(ctx)
	t, err := templateDecode(snap, err, "")
	if err == nil && t.CreatorID != actor {
		return objectdto.Template{}, objectentity.ErrNotFound
	}
	return t, err
}

func (s *Store) listTemplates(rid, actor, token string, documents func(firestore.Query) *firestore.DocumentIterator) (result objectdto.TemplatePage, err error) {
	defer func() { err = normalizeStoreError(err) }()
	result.Items = []objectdto.Template{}
	if !s.ready() {
		return result, objectentity.ErrUnavailable
	}
	scope := firestorekey.JSONDigest([]string{s.ChannelID, rid, actor, "objectTemplates"})
	c := cursor{}
	if token != "" {
		b, e := base64.RawURLEncoding.DecodeString(token)
		if e != nil || json.Unmarshal(b, &c) != nil || c.Scope != scope || !repositoryentity.ValidID(c.ID) {
			return result, objectentity.ErrInput
		}
	}
	q := s.templateParent(rid, actor).Collection("objectTemplates").OrderBy(firestore.DocumentID, firestore.Asc)
	if c.ID != "" {
		q = q.StartAfter(c.ID)
	}
	docs, e := documents(q.Limit(21)).GetAll()
	if e != nil {
		return result, e
	}
	more := len(docs) > 20
	if more {
		docs = docs[:20]
	}
	for _, snap := range docs {
		t, e := templateDecode(snap, nil, rid)
		if e != nil {
			return objectdto.TemplatePage{}, e
		}
		if rid == "" && t.CreatorID != actor {
			return objectdto.TemplatePage{}, objectentity.ErrUnavailable
		}
		result.Items = append(result.Items, t)
		c = cursor{scope, t.ID}
	}
	if more {
		b, _ := json.Marshal(c)
		result.NextCursor = base64.RawURLEncoding.EncodeToString(b)
	}
	return result, nil
}

type templateInstanceNodeDocument struct {
	ObjectID string `firestore:"objectId"`
	ParentID string `firestore:"parentId"`
	Name     string `firestore:"name"`
}

type templateInstanceReceipt struct {
	Nodes           []templateInstanceNodeDocument `firestore:"nodes"`
	SchemaVersion   int64                          `firestore:"schemaVersion"`
	PayloadHash     string                         `firestore:"payloadHash"`
	RootObjectID    string                         `firestore:"rootObjectId"`
	ObjectIDs       []string                       `firestore:"objectIds"`
	TemplateID      string                         `firestore:"templateId"`
	TemplateVersion int64                          `firestore:"templateVersion"`
}

func (s *Store) InstantiateTemplate(ctx context.Context, r repositorydto.ContentScope, actor, key string, snapshot objectdto.Template, parentID string, plan []objectentity.Content, edits ...[]template.Node) (objectdto.TemplateInstance, error) {
	nodes := snapshot.Nodes
	if len(edits) != 0 {
		nodes = edits[0]
	}
	if snapshot.RepositoryID != r.ID || snapshot.Version != 1 || len(plan) != len(nodes) || len(plan) == 0 || len(plan) > service.MaxTemplateNodes {
		return objectdto.TemplateInstance{}, objectentity.ErrInput
	}
	return s.instantiateTemplate(ctx, r, actor, key, snapshot, parentID, nodes, plan, len(edits) != 0, false)
}

func (s *Store) InstantiatePersonalTemplate(ctx context.Context, r repositorydto.ContentScope, actor, id, key, parentID string, edits []template.Node, version int64) (objectdto.TemplateInstance, error) {
	source := objectdto.Template{ID: id, CreatorID: actor, Version: version}
	return s.instantiateTemplate(ctx, r, actor, key, source, parentID, edits, nil, true, true)
}

func (s *Store) instantiateTemplate(ctx context.Context, r repositorydto.ContentScope, actor, key string, snapshot objectdto.Template, parentID string, nodes []template.Node, plan []objectentity.Content, edited, personal bool) (result objectdto.TemplateInstance, err error) {
	defer func() { err = normalizeStoreError(err) }()
	if !s.ready() {
		return result, objectentity.ErrUnavailable
	}
	parent := s.repositoryRef(r.ID)
	rec := parent.Collection("objectTemplateInstanceReceipts").Doc(firestorekey.JSONDigest([]string{actor, key}))
	payload := firestorekey.JSONDigest(struct {
		TemplateID string
		Version    int64
		ParentID   string
	}{snapshot.ID, snapshot.Version, parentID})
	if edited {
		payload = firestorekey.JSONDigest(struct {
			Base  string
			Nodes []template.Node
		}{payload, nodes})
	}
	if personal {
		payload = firestorekey.JSONDigest([]string{"personal", payload})
	}
	ids := make(map[string]string, len(nodes))
	refs := make([]*firestore.DocumentRef, len(nodes))
	rootID := ""
	for i, n := range nodes {
		seed := parent.Collection("objects").NewDoc().ID
		id := firestorekey.JSONDigest([]string{seed, actor, key, n.ID})[:32]
		refs[i] = parent.Collection("objects").Doc(id)
		ids[n.ID] = id
		if n.ParentID == "" {
			rootID = id
		}
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = objectdto.TemplateInstance{}
		if e := s.requireRepositoryWriteAccess(tx, r, actor); e != nil {
			return e
		}
		old, e := tx.Get(rec)
		if e == nil {
			var receipt templateInstanceReceipt
			if e = old.DataTo(&receipt); e != nil {
				return e
			}
			if receipt.SchemaVersion != 1 || !repositoryentity.ValidID(receipt.RootObjectID) || len(receipt.PayloadHash) != 64 || len(receipt.ObjectIDs) == 0 || receipt.TemplateVersion < 1 || !repositoryentity.ValidID(receipt.TemplateID) {
				return objectentity.ErrUnavailable
			}
			if receipt.PayloadHash != payload {
				return objectentity.ErrCreationConflict
			}
			result = objectdto.TemplateInstance{RootObjectID: receipt.RootObjectID, ObjectIDs: receipt.ObjectIDs, TemplateID: receipt.TemplateID, TemplateVersion: receipt.TemplateVersion}
			for _, n := range receipt.Nodes {
				result.Nodes = append(result.Nodes, objectdto.TemplateInstanceNode{ObjectID: n.ObjectID, ParentID: n.ParentID, Name: n.Name})
			}
			if len(result.Nodes) != len(result.ObjectIDs) {
				return objectentity.ErrUnavailable
			}
			return nil
		}
		if status.Code(e) != codes.NotFound {
			return e
		}
		saved, e := tx.Get(s.templateParent(snapshot.RepositoryID, actor).Collection("objectTemplates").Doc(snapshot.ID))
		current, e := templateDecode(saved, e, snapshot.RepositoryID)
		if e != nil {
			return e
		}
		creationPlan := plan
		if personal {
			if current.CreatorID != actor {
				return objectentity.ErrNotFound
			}
			if current.Version != snapshot.Version {
				return objectentity.ErrConflict
			}
			_, creationPlan, e = service.PlanTemplateInstance(current.Version, service.Definition{Name: current.Name, Nodes: current.Nodes}, nodes)
			if e != nil {
				return e
			}
		} else if !reflect.DeepEqual(current, snapshot) {
			return objectentity.ErrConflict
		}
		if parentID != "" {
			snap, e := tx.Get(parent.Collection("objects").Doc(parentID))
			if _, e = decode(snap, e, r.ID); e != nil {
				return e
			}
		}
		// All reads precede every write. Objects and the replay receipt commit together.
		result = objectdto.TemplateInstance{RootObjectID: rootID, TemplateID: snapshot.ID, TemplateVersion: snapshot.Version, ObjectIDs: make([]string, len(creationPlan))}
		for i, n := range nodes {
			c := creationPlan[i]
			c.ParentID = parentID
			if n.ParentID != "" {
				c.ParentID = ids[n.ParentID]
			}
			object, e := objectentity.New(refs[i].ID, r.ID, actor, c, now)
			if e != nil {
				return e
			}
			object.TemplateID = snapshot.ID
			object.TemplateVersion = snapshot.Version
			object.TemplateNodeID = n.ID
			if e = tx.Create(refs[i], encode(object)); e != nil {
				return e
			}
			result.ObjectIDs[i] = object.ID
			result.Nodes = append(result.Nodes, objectdto.TemplateInstanceNode{ObjectID: object.ID, ParentID: c.ParentID, Name: c.Name})
		}
		receiptNodes := make([]templateInstanceNodeDocument, len(result.Nodes))
		for i, n := range result.Nodes {
			receiptNodes[i] = templateInstanceNodeDocument{n.ObjectID, n.ParentID, n.Name}
		}
		return tx.Create(rec, templateInstanceReceipt{Nodes: receiptNodes, SchemaVersion: 1, PayloadHash: payload, RootObjectID: rootID, ObjectIDs: result.ObjectIDs, TemplateID: snapshot.ID, TemplateVersion: snapshot.Version})
	})
	if err != nil {
		return objectdto.TemplateInstance{}, err
	}
	return result, nil
}
