package firestore

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	db "cloud.google.com/go/firestore"
	labeldto "github.com/963sup/line-mini-app-bot/internal/business/label/application/dto"
	labelport "github.com/963sup/line-mini-app-bot/internal/business/label/application/port"
	labelmodel "github.com/963sup/line-mini-app-bot/internal/business/label/domain"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/963sup/line-mini-app-bot/internal/platform/grpcstatus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var _ labelport.Store = (*Store)(nil)

type Store struct {
	Client        *db.Client
	ChannelID     string
	CanContribute func(*db.Transaction, string, string, string) (bool, error)
}

func (s *Store) repositoryRef(id string) *db.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("repositories").Doc(id)
}
func (s *Store) ready() bool {
	return s != nil && s.Client != nil && s.ChannelID != "" && s.CanContribute != nil
}

// LabelsExist only reads within the caller's transaction, before its writes.
func (s *Store) LabelsExist(tx *db.Transaction, repositoryID string, ids []string) (bool, error) {
	if !s.ready() {
		return false, labelmodel.ErrUnavailable
	}
	if len(ids) > labelmodel.MaxAssignments {
		return false, nil
	}
	for _, id := range ids {
		if !repositoryDomainEntity.ValidID(id) {
			return false, nil
		}
		snap, err := tx.Get(s.repositoryRef(repositoryID).Collection("labels").Doc(id))
		if status.Code(err) == codes.NotFound {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if _, err := decodeLabel(snap, nil, repositoryID); err != nil {
			return false, err
		}
	}
	return true, nil
}

type cursor struct{ Scope, ID string }

type labelDocument struct {
	SchemaVersion int64     `firestore:"schemaVersion"`
	ID            string    `firestore:"id"`
	RepositoryID  string    `firestore:"repositoryId"`
	Name          string    `firestore:"name"`
	NameKey       string    `firestore:"nameKey"`
	AuthorID      string    `firestore:"authorId"`
	CreatedAt     time.Time `firestore:"createdAt"`
}
type (
	labelBinding struct {
		SchemaVersion int64  `firestore:"schemaVersion"`
		LabelID       string `firestore:"labelId"`
	}
	labelReceipt struct {
		SchemaVersion int64  `firestore:"schemaVersion"`
		LabelID       string `firestore:"labelId"`
		PayloadHash   string `firestore:"payloadHash"`
	}
)

func labelError(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{labelmodel.ErrInput, labelmodel.ErrStaleName, labelmodel.ErrNotFound, labelmodel.ErrNameConflict, labelmodel.ErrCreationConflict, labelmodel.ErrUnavailable, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			return known
		}
	}
	if errors.Is(err, repositoryDomainEntity.ErrNotFound) {
		return labelmodel.ErrNotFound
	}
	return grpcstatus.NormalizeContextError(err)
}

func decodeLabel(snap *db.DocumentSnapshot, err error, scope string) (labelmodel.Label, error) {
	if status.Code(err) == codes.NotFound {
		return labelmodel.Label{}, labelmodel.ErrUnavailable
	}
	if err != nil {
		return labelmodel.Label{}, err
	}
	var d labelDocument
	if err := snap.DataTo(&d); err != nil {
		return labelmodel.Label{}, err
	}
	name, err := labelmodel.NormalizeName(d.Name)
	if err != nil || d.SchemaVersion != 1 || d.ID != snap.Ref.ID || !repositoryDomainEntity.ValidID(d.ID) || d.RepositoryID != scope || name != d.Name || d.NameKey != labelmodel.NameKey(d.Name) || d.AuthorID == "" || d.CreatedAt.IsZero() {
		return labelmodel.Label{}, labelmodel.ErrUnavailable
	}
	return labelmodel.Label{ID: d.ID, RepositoryID: d.RepositoryID, Name: d.Name, CreatedAt: d.CreatedAt}, nil
}

func (s *Store) ListLabels(ctx context.Context, scope repositorydto.ContentScope, actor, value string) (result labeldto.Page, err error) {
	defer func() { err = labelError(err) }()
	result.Items = []labelmodel.Label{}
	if !s.ready() {
		return result, labelmodel.ErrUnavailable
	}
	encoded, err := json.Marshal([]string{"repository-label-list", s.ChannelID, scope.ID, actor})
	if err != nil {
		return result, err
	}
	scopeKey := firestorekey.Digest(encoded)
	var c cursor
	if value != "" {
		b, e := base64.RawURLEncoding.DecodeString(value)
		if e != nil || json.Unmarshal(b, &c) != nil || c.Scope != scopeKey || !repositoryDomainEntity.ValidID(c.ID) {
			return result, labelmodel.ErrInput
		}
	}
	q := s.repositoryRef(scope.ID).Collection("labels").OrderBy(db.DocumentID, db.Asc)
	if c.ID != "" {
		q = q.StartAfter(c.ID)
	}
	docs, err := q.Limit(21).Documents(ctx).GetAll()
	if err != nil {
		return result, err
	}
	more := len(docs) > 20
	if more {
		docs = docs[:20]
	}
	for _, snap := range docs {
		item, err := decodeLabel(snap, nil, scope.ID)
		if err != nil {
			return labeldto.Page{}, err
		}
		result.Items = append(result.Items, item)
		c = cursor{Scope: scopeKey, ID: item.ID}
	}
	if more {
		b, err := json.Marshal(c)
		if err != nil {
			return labeldto.Page{}, err
		}
		result.NextCursor = base64.RawURLEncoding.EncodeToString(b)
	}
	return result, nil
}

func (s *Store) CreateLabel(ctx context.Context, scope repositorydto.ContentScope, actor, creationKey, name string) (result labelmodel.Label, err error) {
	defer func() { err = labelError(err) }()
	if !s.ready() {
		return result, labelmodel.ErrUnavailable
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return result, err
	}
	id, now := hex.EncodeToString(random[:]), time.Now().UTC().Truncate(time.Microsecond)
	payload, err := json.Marshal(struct {
		Version int    `json:"version"`
		Name    string `json:"name"`
	}{1, name})
	if err != nil {
		return result, err
	}
	encoded, err := json.Marshal([]string{"repository-label-create", actor, creationKey})
	if err != nil {
		return result, err
	}
	parent := s.repositoryRef(scope.ID)
	catalog := parent.Collection("labels")
	receipt := parent.Collection("labelCreationReceipts").Doc(firestorekey.Digest(encoded))
	nameKey := labelmodel.NameKey(name)
	binding := parent.Collection("labelNames").Doc(firestorekey.Digest([]byte(nameKey)))
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *db.Transaction) error {
		result = labelmodel.Label{}
		allowed, err := s.CanContribute(tx, scope.ID, scope.OwnerID, actor)
		if err != nil {
			return err
		}
		if !allowed {
			return labelmodel.ErrNotFound
		}
		snap, err := tx.Get(receipt)
		if err == nil {
			var prior labelReceipt
			if err := snap.DataTo(&prior); err != nil {
				return err
			}
			if prior.SchemaVersion != 1 || !repositoryDomainEntity.ValidID(prior.LabelID) {
				return labelmodel.ErrUnavailable
			}
			if prior.PayloadHash != firestorekey.Digest(payload) {
				return labelmodel.ErrCreationConflict
			}
			item, err := tx.Get(catalog.Doc(prior.LabelID))
			result, err = decodeLabel(item, err, scope.ID)
			if err != nil {
				return err
			}
			currentBinding := parent.Collection("labelNames").Doc(firestorekey.Digest([]byte(labelmodel.NameKey(result.Name))))
			snap, err = tx.Get(currentBinding)
			if status.Code(err) == codes.NotFound {
				return labelmodel.ErrUnavailable
			}
			if err != nil {
				return err
			}
			var linked labelBinding
			if err := snap.DataTo(&linked); err != nil {
				return err
			}
			if linked.SchemaVersion != 1 || linked.LabelID != result.ID {
				return labelmodel.ErrUnavailable
			}
			return nil
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		snap, err = tx.Get(binding)
		if err == nil {
			var linked labelBinding
			if err := snap.DataTo(&linked); err != nil {
				return err
			}
			if linked.SchemaVersion != 1 || !repositoryDomainEntity.ValidID(linked.LabelID) {
				return labelmodel.ErrUnavailable
			}
			snap, err := tx.Get(catalog.Doc(linked.LabelID))
			existing, err := decodeLabel(snap, err, scope.ID)
			if err != nil {
				return err
			}
			if labelmodel.NameKey(existing.Name) != nameKey {
				return labelmodel.ErrUnavailable
			}
			return labelmodel.ErrNameConflict
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		d := labelDocument{1, id, scope.ID, name, nameKey, actor, now}
		if err := tx.Create(catalog.Doc(id), d); err != nil {
			return err
		}
		if err := tx.Create(binding, labelBinding{1, id}); err != nil {
			return err
		}
		if err := tx.Create(receipt, labelReceipt{1, id, firestorekey.Digest(payload)}); err != nil {
			return err
		}
		result = labelmodel.Label{ID: id, RepositoryID: scope.ID, Name: name, CreatedAt: now}
		return nil
	})
	if err != nil {
		return labelmodel.Label{}, err
	}
	return result, nil
}

func (s *Store) RenameLabel(ctx context.Context, scope repositorydto.ContentScope, actor, id, expected, name string) (result labelmodel.Label, err error) {
	defer func() { err = labelError(err) }()
	if !s.ready() {
		return result, labelmodel.ErrUnavailable
	}
	parent := s.repositoryRef(scope.ID)
	item := parent.Collection("labels").Doc(id)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *db.Transaction) error {
		allowed, err := s.CanContribute(tx, scope.ID, scope.OwnerID, actor)
		if err != nil {
			return err
		}
		if !allowed {
			return labelmodel.ErrNotFound
		}
		snap, e := tx.Get(item)
		if status.Code(e) == codes.NotFound {
			return labelmodel.ErrNotFound
		}
		result, e = decodeLabel(snap, e, scope.ID)
		if e != nil {
			return e
		}
		if result.Name == name {
			return nil
		}
		if result.Name != expected {
			return labelmodel.ErrStaleName
		}
		oldKey, newKey := labelmodel.NameKey(expected), labelmodel.NameKey(name)
		names := parent.Collection("labelNames")
		old := names.Doc(firestorekey.Digest([]byte(oldKey)))
		snap, e = tx.Get(old)
		if e != nil {
			return e
		}
		var binding labelBinding
		if e = snap.DataTo(&binding); e != nil {
			return e
		}
		if binding.SchemaVersion != 1 || binding.LabelID != id {
			return labelmodel.ErrUnavailable
		}
		if oldKey != newKey {
			next := names.Doc(firestorekey.Digest([]byte(newKey)))
			_, e = tx.Get(next)
			if e == nil {
				return labelmodel.ErrNameConflict
			}
			if status.Code(e) != codes.NotFound {
				return e
			}
			if e = tx.Create(next, binding); e != nil {
				return e
			}
			if e = tx.Delete(old); e != nil {
				return e
			}
		}
		result.Name = name
		return tx.Update(item, []db.Update{{Path: "name", Value: name}, {Path: "nameKey", Value: newKey}})
	})
	if err != nil {
		return labelmodel.Label{}, err
	}
	return result, nil
}
