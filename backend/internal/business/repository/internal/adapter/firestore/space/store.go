package firestore

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	spacedto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto/space"
	spaceport "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/port/space"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	spaceentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity/space"
)

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"time"

	"cloud.google.com/go/firestore"

	firestoreutil "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

type Store struct {
	AllowsRepository func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	Client           *firestore.Client
	ChannelID        string
}

var _ spaceport.Store = (*Store)(nil)

type document struct {
	ID            string    `firestore:"id"`
	RepositoryID  string    `firestore:"repositoryId"`
	Name          string    `firestore:"name"`
	CreatorID     string    `firestore:"creatorId"`
	SchemaVersion int64     `firestore:"schemaVersion"`
	Version       int64     `firestore:"version"`
	CreatedAt     time.Time `firestore:"createdAt"`
	UpdatedAt     time.Time `firestore:"updatedAt"`
}

func encode(s spaceentity.Space) document {
	return document{ID: s.ID, RepositoryID: s.RepositoryID, Name: s.Name, CreatorID: s.CreatorID, SchemaVersion: 1, Version: s.Version, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt}
}

func decode(snap *firestore.DocumentSnapshot, err error, rid string) (spaceentity.Space, error) {
	if status.Code(err) == codes.NotFound {
		return spaceentity.Space{}, spaceentity.ErrNotFound
	}
	if err != nil {
		return spaceentity.Space{}, err
	}
	var d document
	if e := snap.DataTo(&d); e != nil {
		return spaceentity.Space{}, e
	}
	n, e := spaceentity.NormalizeName(d.Name)
	if e != nil || n != d.Name || d.ID != snap.Ref.ID || !repositoryentity.ValidID(d.ID) || d.RepositoryID != rid || d.SchemaVersion != 1 || d.CreatorID == "" || d.Version != 1 || d.CreatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) {
		return spaceentity.Space{}, spaceentity.ErrUnavailable
	}
	return spaceentity.Space{ID: d.ID, RepositoryID: d.RepositoryID, Name: d.Name, CreatorID: d.CreatorID, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}, nil
}
func (s *Store) ready() bool { return s != nil && s.Client != nil && s.ChannelID != "" }
func (s *Store) repositoryRef(rid string) *firestore.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("repositories").Doc(rid)
}

func (s *Store) Get(ctx context.Context, r repositoryentity.Repository, actor, id string) (result spaceentity.Space, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, spaceentity.ErrUnavailable
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.requirePermission(tx, r, actor, auth.ViewRepository); err != nil {
			return err
		}
		snap, e := tx.Get(s.repositoryRef(r.ID).Collection("spaces").Doc(id))
		result, e = decode(snap, e, r.ID)
		return e
	}, firestore.ReadOnly)
	if err != nil {
		return spaceentity.Space{}, err
	}
	return result, nil
}

type cursor struct{ Scope, ID string }

func (s *Store) List(ctx context.Context, r repositoryentity.Repository, actor, token string) (result spacedto.Page, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	result.Items = []spaceentity.Space{}
	if !s.ready() {
		return result, spaceentity.ErrUnavailable
	}
	scope := firestorekey.JSONDigest([]string{s.ChannelID, r.ID, actor})
	c := cursor{}
	if token != "" {
		b, e := base64.RawURLEncoding.DecodeString(token)
		if e != nil || json.Unmarshal(b, &c) != nil || c.Scope != scope || !repositoryentity.ValidID(c.ID) {
			return result, spaceentity.ErrInput
		}
	}
	q := s.repositoryRef(r.ID).Collection("spaces").OrderBy(firestore.DocumentID, firestore.Asc)
	if c.ID != "" {
		q = q.StartAfter(c.ID)
	}
	var docs []*firestore.DocumentSnapshot
	e := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.requirePermission(tx, r, actor, auth.ViewRepository); err != nil {
			return err
		}
		var err error
		docs, err = tx.Documents(q.Limit(21)).GetAll()
		return err
	}, firestore.ReadOnly)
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
			return spacedto.Page{}, e
		}
		result.Items = append(result.Items, i)
		c = cursor{scope, i.ID}
	}
	if more {
		b, _ := json.Marshal(c)
		result.NextCursor = base64.RawURLEncoding.EncodeToString(b)
	}
	return result, nil
}

func (s *Store) requirePermission(tx *firestore.Transaction, r repositoryentity.Repository, actor string, permission auth.RepositoryPermission) error {
	if s.AllowsRepository == nil {
		return spaceentity.ErrUnavailable
	}
	allowed, err := s.AllowsRepository(tx, r.ID, r.OwnerID, actor, permission)
	if err != nil {
		return err
	}
	if !allowed {
		return spaceentity.ErrNotFound
	}
	return nil
}

type receipt struct {
	SchemaVersion int64  `firestore:"schemaVersion"`
	ID            string `firestore:"id"`
	PayloadHash   string `firestore:"payloadHash"`
}

func (s *Store) Create(ctx context.Context, r repositoryentity.Repository, actor, key string, name string) (result spaceentity.Space, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, spaceentity.ErrUnavailable
	}
	var random [16]byte
	if _, e := rand.Read(random[:]); e != nil {
		return result, e
	}
	id := hex.EncodeToString(random[:])
	now := time.Now().UTC().Truncate(time.Microsecond)
	parent := s.repositoryRef(r.ID)
	ref := parent.Collection("spaces").Doc(id)
	// Space receipts do not allocate repository resource numbers.
	rec := parent.Collection("spaceCreationReceipts").Doc(firestorekey.JSONDigest([]string{actor, key}))
	payload := firestorekey.JSONDigest(struct{ Name string }{name})
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = spaceentity.Space{}
		if e := s.requirePermission(tx, r, actor, auth.WriteRepositoryContent); e != nil {
			return e
		}
		prior, e := tx.Get(rec)
		if e == nil {
			var old receipt
			if e = prior.DataTo(&old); e != nil {
				return e
			}
			if old.SchemaVersion != 1 || !repositoryentity.ValidID(old.ID) || len(old.PayloadHash) != 64 {
				return spaceentity.ErrUnavailable
			}
			if old.PayloadHash != payload {
				return spaceentity.ErrCreationConflict
			}
			snap, e := tx.Get(parent.Collection("spaces").Doc(old.ID))
			result, e = decode(snap, e, r.ID)
			if e == nil && result.CreatorID != actor {
				return spaceentity.ErrUnavailable
			}
			return e
		}
		if status.Code(e) != codes.NotFound {
			return e
		}
		result = spaceentity.Space{ID: id, RepositoryID: r.ID, Name: name, CreatorID: actor, Version: 1, CreatedAt: now, UpdatedAt: now}
		if e = tx.Create(ref, encode(result)); e != nil {
			return e
		}
		return tx.Create(rec, receipt{1, id, payload})
	})
	if err != nil {
		return spaceentity.Space{}, err
	}
	return result, nil
}

// Reference reads the scoped Space identity and label in the caller's transaction.
func reference(tx *firestore.Transaction, repository *firestore.DocumentRef, id string) (name string, version int64, err error) {
	snap, err := tx.Get(repository.Collection("spaces").Doc(id))
	if err != nil {
		return "", 0, err
	}
	var d document
	if err := snap.DataTo(&d); err != nil {
		return "", 0, err
	}
	if d.ID != id || d.RepositoryID != repository.ID {
		return "", 0, status.Error(codes.NotFound, "space reference")
	}
	return d.Name, d.SchemaVersion, nil
}

// ReferenceName returns the label captured by a journal in its publish transaction.
func ReferenceName(tx *firestore.Transaction, channel *firestore.DocumentRef, repositoryID, id string) (string, error) {
	name, _, err := reference(tx, channel.Collection("repositories").Doc(repositoryID), id)
	if err == nil && name == "" {
		return "", status.Error(codes.NotFound, "space name")
	}
	return name, err
}

// CheckAssignment validates a current-schema Space under the authorized Repository.
func CheckAssignment(tx *firestore.Transaction, repository *firestore.DocumentRef, id string) error {
	_, version, err := reference(tx, repository, id)
	if err == nil && version != 1 {
		return status.Error(codes.NotFound, "space schema")
	}
	return err
}
