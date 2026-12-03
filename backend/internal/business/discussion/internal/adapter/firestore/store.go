package firestore

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/discussion"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/label"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	"github.com/963sup/line-mini-app-bot/internal/platform/writeoutcome"
)

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	discussionport "github.com/963sup/line-mini-app-bot/internal/business/discussion/internal/application/port"
	discussionentity "github.com/963sup/line-mini-app-bot/internal/business/discussion/internal/domain/entity"

	"cloud.google.com/go/firestore"

	firestoreutil "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Numberer interface {
	CreateNumberedResource(context.Context, repository.NumberedCreation, func(context.Context, *firestore.Transaction, repository.NumberedResource) error) (repository.NumberedResource, error)
}
type Store struct {
	Byline           func(*firestore.Transaction, string, string) (*identity.Attribution, error)
	AllowsRepository func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	Client           *firestore.Client
	ChannelID        string
	Numbers          Numberer
	Labels           LabelValidator
}

type LabelValidator interface {
	LabelsExist(*firestore.Transaction, string, []string) (bool, error)
}

var _ discussionport.Store = (*Store)(nil)

type document struct {
	SchemaVersion int64     `firestore:"schemaVersion"`
	ID            string    `firestore:"id"`
	RepositoryID  string    `firestore:"repositoryId"`
	Number        int64     `firestore:"number"`
	Title         string    `firestore:"title"`
	Body          string    `firestore:"body"`
	AuthorID      string    `firestore:"authorId"`
	Version       int64     `firestore:"version"`
	CreatedAt     time.Time `firestore:"createdAt"`
	UpdatedAt     time.Time `firestore:"updatedAt"`
	LabelIDs      []string  `firestore:"labelIds,omitempty"`
}

func encode(i discussion.Discussion) document {
	return document{1, i.ID, i.RepositoryID, i.Number, i.Title, i.Body, i.AuthorID, i.Version, i.CreatedAt, i.UpdatedAt, append([]string{}, i.LabelIDs...)}
}

func decode(snap *firestore.DocumentSnapshot, err error, repositoryID string) (discussion.Discussion, error) {
	if status.Code(err) == codes.NotFound {
		return discussion.Discussion{}, discussion.ErrNotFound
	}
	if err != nil {
		return discussion.Discussion{}, err
	}
	var d document
	if err := snap.DataTo(&d); err != nil {
		return discussion.Discussion{}, err
	}
	c, err := discussionentity.Normalize(discussion.Content{Title: d.Title, Body: d.Body})
	ids, idErr := label.NormalizeIDs(d.LabelIDs)
	if idErr != nil {
		return discussion.Discussion{}, discussionport.ErrUnavailable
	}
	if err != nil || !d.validForProjectReference(snap.Ref.ID, repositoryID) || !repository.ValidResourceID(d.ID) || d.Number < 1 || d.Number > repository.MaxResourceNumber || d.Version < 1 || d.Version > repository.MaxResourceNumber || d.AuthorID == "" || d.CreatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) || c.Title != d.Title || c.Body != d.Body {
		return discussion.Discussion{}, discussionport.ErrUnavailable
	}
	return discussion.Discussion{ID: d.ID, RepositoryID: d.RepositoryID, Number: d.Number, Title: d.Title, Body: d.Body, AuthorID: d.AuthorID, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, LabelIDs: ids}, nil
}

func (s *Store) repositoryRef(id string) *firestore.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("repositories").Doc(id)
}
func (s *Store) ready() bool { return s != nil && s.Client != nil && s.ChannelID != "" }

// Translate at the adapter boundary; SDK status/cause never becomes a domain dependency.

func translateStoreError(err error) error {
	if err == nil {
		return nil
	}
	for _, known := range []error{discussion.ErrInput, discussion.ErrNotFound, discussion.ErrForbidden, discussion.ErrConflict, discussion.ErrCreationConflict, discussionport.ErrUnavailable, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			return err
		}
	}
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return discussion.ErrNotFound
	case errors.Is(err, repository.ErrCreationConflict):
		return discussion.ErrCreationConflict
	default:
		return firestoreutil.NormalizeContextError(err)
	}
}

func (s *Store) Get(ctx context.Context, scope repository.ContentScope, actor, id string) (result discussion.Discussion, err error) {
	defer func() { err = translateStoreError(err) }()
	if !s.ready() {
		return result, discussionport.ErrUnavailable
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.requirePermission(tx, scope, actor, auth.ViewRepositoryCollaboration); err != nil {
			return err
		}
		snap, err := tx.Get(s.repositoryRef(scope.ID).Collection("discussions").Doc(id))
		result, err = decode(snap, err, scope.ID)
		if err != nil {
			return err
		}

		result.AudienceOnly = !scope.CanReadProtected
		if s.Byline != nil {
			result.Author, err = s.Byline(tx, actor, result.AuthorID)
			if err != nil {
				return err
			}
			repository.RecordByline(ctx, result.AuthorID, result.Author)
		}
		return nil
	}, firestore.ReadOnly)
	return result, err
}

type cursor struct {
	Scope  string
	Number int64
}

func (s *Store) List(ctx context.Context, scope repository.ContentScope, actor string, f discussion.Filter) (result discussion.Page, err error) {
	defer func() { err = translateStoreError(err) }()
	result.Items = []discussion.Discussion{}
	if !s.ready() {
		return result, discussionport.ErrUnavailable
	}
	key, err := json.Marshal([]string{s.ChannelID, scope.ID, actor, f.Query})
	if err != nil {
		return result, err
	}
	scopeKey := firestorekey.Digest(key)
	var c cursor
	if f.Cursor != "" {
		b, decodeErr := base64.RawURLEncoding.DecodeString(f.Cursor)
		if decodeErr != nil || json.Unmarshal(b, &c) != nil || c.Scope != scopeKey || c.Number < 1 || c.Number > repository.MaxResourceNumber {
			return result, discussion.ErrInput
		}
	}
	q := s.repositoryRef(scope.ID).Collection("discussions").OrderBy("number", firestore.Desc)
	if c.Number != 0 {
		q = q.StartAfter(c.Number)
	}

	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.requirePermission(tx, scope, actor, auth.ViewRepositoryCollaboration); err != nil {
			return err
		}
		docs, err := tx.Documents(q.Limit(21)).GetAll()
		if err != nil {
			return err
		}

		result = discussion.Page{Items: []discussion.Discussion{}}
		more := len(docs) > 20
		if more {
			docs = docs[:20]
		}
		for _, snap := range docs {
			i, err := decode(snap, nil, scope.ID)
			if err != nil {
				return err
			}
			c = cursor{Scope: scopeKey, Number: i.Number}
			if strings.Contains(strings.ToLower(i.Title), strings.ToLower(f.Query)) {
				i.AudienceOnly = !scope.CanReadProtected
				if s.Byline != nil {
					i.Author, err = s.Byline(tx, actor, i.AuthorID)
					if err != nil {
						return err
					}
					repository.RecordByline(ctx, i.AuthorID, i.Author)
				}
				result.Items = append(result.Items, i)
			}
		}
		if more {
			b, err := json.Marshal(c)
			if err != nil {
				return err
			}
			result.NextCursor = base64.RawURLEncoding.EncodeToString(b)
		}
		return nil
	}, firestore.ReadOnly)
	return result, err
}

func (s *Store) Create(ctx context.Context, repo repository.ContentScope, actorID, idempotencyKey string, content discussion.Content) (result discussion.Discussion, err error) {
	defer func() { err = translateStoreError(err) }()
	if !s.ready() || s.Numbers == nil {
		return result, discussionport.ErrUnavailable
	}
	// This explicit v1 encoding is persisted as the creation receipt's payload hash.
	payload, err := json.Marshal(struct {
		Version int    `json:"version"`
		Title   string `json:"title"`
		Body    string `json:"body"`
	}{1, content.Title, content.Body})
	if err != nil {
		return result, err
	}
	reference, err := s.Numbers.CreateNumberedResource(ctx, repository.NumberedCreation{RepositoryID: repo.ID, OwnerID: repo.OwnerID, ActorID: actorID, ResourceType: "discussion", IdempotencyKey: idempotencyKey, PayloadHash: firestorekey.Digest(payload)}, func(_ context.Context, tx *firestore.Transaction, ref repository.NumberedResource) error {
		i := discussion.Discussion{ID: ref.ResourceID, RepositoryID: repo.ID, Number: ref.Number, Title: content.Title, Body: content.Body, AuthorID: actorID, Version: 1, CreatedAt: ref.CreatedAt, UpdatedAt: ref.CreatedAt}
		return tx.Create(s.repositoryRef(repo.ID).Collection("discussions").Doc(i.ID), encode(i))
	})
	if err != nil {
		return result, err
	}
	// Replays return the same identity/number and its current persisted snapshot.
	return writeoutcome.AfterCommit(s.Get(ctx, repo, actorID, reference.ResourceID))
}

type change struct {
	ActorID string    `firestore:"actorId"`
	Version int64     `firestore:"version"`
	At      time.Time `firestore:"at"`
}

func (s *Store) RunUpdate(ctx context.Context, scope repository.ContentScope, actor, id string, update func(discussionport.UpdateWork) (discussion.Discussion, error)) (result discussion.Discussion, err error) {
	defer func() { err = translateStoreError(err) }()
	if !s.ready() {
		return result, discussionport.ErrUnavailable
	}
	parent := s.repositoryRef(scope.ID)
	ref := parent.Collection("discussions").Doc(id)
	err = s.Client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		var err error
		_, err = update(updateWork{tx: tx, store: s, scope: scope, parent: parent, ref: ref})
		return err
	})
	if err != nil {
		return discussion.Discussion{}, err
	}
	return writeoutcome.AfterCommit(s.Get(ctx, scope, actor, id))
}

type updateWork struct {
	tx          *firestore.Transaction
	store       *Store
	scope       repository.ContentScope
	parent, ref *firestore.DocumentRef
}

func (w updateWork) CheckPermission(actor string, permission auth.RepositoryPermission) error {
	return w.store.requirePermission(w.tx, w.scope, actor, permission)
}

func (s *Store) requirePermission(tx *firestore.Transaction, r repository.ContentScope, actor string, permission auth.RepositoryPermission) error {
	if s.AllowsRepository == nil {
		return discussionport.ErrUnavailable
	}
	allowed, err := s.AllowsRepository(tx, r.ID, r.OwnerID, actor, permission)
	if err != nil {
		return err
	}
	if !allowed {
		return discussion.ErrNotFound
	}
	return nil
}

func (w updateWork) Current() (discussion.Discussion, error) {
	snap, err := w.tx.Get(w.ref)
	return decode(snap, err, w.scope.ID)
}

func (w updateWork) ValidateLabels(ids []string) error {
	if w.store.Labels == nil {
		return discussionport.ErrUnavailable
	}
	exists, err := w.store.Labels.LabelsExist(w.tx, w.scope.ID, ids)
	if err == nil && !exists {
		return discussion.ErrInput
	}
	return err
}

func (w updateWork) Save(actor string, previous, updated discussion.Discussion) error {
	if err := w.tx.Set(w.ref, encode(updated)); err != nil {
		return err
	}
	return w.tx.Create(w.ref.Collection("changes").Doc(strconv.FormatInt(updated.Version, 10)), change{ActorID: actor, Version: updated.Version, At: updated.UpdatedAt})
}

func maxTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return b
	}
	return a
}

func CountRepositoryDiscussions(tx *firestore.Transaction, repository *firestore.DocumentRef) (int64, error) {
	q := repository.Collection("discussions").Select("id", "schemaVersion", "repositoryId")
	rows, err := tx.Documents(q).GetAll()
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		var doc document
		if err := row.DataTo(&doc); err != nil {
			return 0, err
		}
		if doc.SchemaVersion != 1 || doc.ID != row.Ref.ID || doc.RepositoryID != repository.ID {
			return 0, discussionport.ErrUnavailable
		}
	}
	return int64(len(rows)), nil
}

func (d document) validForProjectReference(id, rid string) bool {
	return d.SchemaVersion == 1 && d.ID == id && d.RepositoryID == rid && d.Title != ""
}

// ProjectReference reads Discussion-owned display data in the caller's transaction.
func ProjectReference(tx *firestore.Transaction, channel *firestore.DocumentRef, repositoryID, id string) (string, error) {
	snap, err := tx.Get(channel.Collection("repositories").Doc(repositoryID).Collection("discussions").Doc(id))
	if err != nil {
		return "", err
	}
	var d document
	if err := snap.DataTo(&d); err != nil {
		return "", err
	}
	if !d.validForProjectReference(id, repositoryID) {
		return "", discussionport.ErrUnavailable
	}
	return d.Title, nil
}
