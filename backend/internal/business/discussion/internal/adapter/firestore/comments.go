package firestore

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/discussion"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"time"

	discussionport "github.com/963sup/line-mini-app-bot/internal/business/discussion/internal/application/port"
	discussionentity "github.com/963sup/line-mini-app-bot/internal/business/discussion/internal/domain/entity"

	"cloud.google.com/go/firestore"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type commentDocument struct {
	SchemaVersion int64     `firestore:"schemaVersion"`
	ID            string    `firestore:"id"`
	RepositoryID  string    `firestore:"repositoryId"`
	DiscussionID  string    `firestore:"discussionId"`
	Body          string    `firestore:"body"`
	AuthorID      string    `firestore:"authorId"`
	Version       int64     `firestore:"version"`
	CreatedAt     time.Time `firestore:"createdAt"`
	UpdatedAt     time.Time `firestore:"updatedAt"`
}

func encodeComment(c discussion.Comment) commentDocument {
	return commentDocument{1, c.ID, c.RepositoryID, c.DiscussionID, c.Body, c.AuthorID, c.Version, c.CreatedAt, c.UpdatedAt}
}

func decodeComment(snap *firestore.DocumentSnapshot, err error, repositoryID, discussionID string) (discussion.Comment, error) {
	if status.Code(err) == codes.NotFound {
		return discussion.Comment{}, discussion.ErrNotFound
	}
	if err != nil {
		return discussion.Comment{}, err
	}
	var d commentDocument
	if err := snap.DataTo(&d); err != nil {
		return discussion.Comment{}, err
	}
	body, err := discussionentity.NormalizeComment(d.Body)
	if err != nil || body != d.Body || d.SchemaVersion != 1 || d.ID != snap.Ref.ID || !repository.ValidResourceID(d.ID) || d.RepositoryID != repositoryID || d.DiscussionID != discussionID || d.AuthorID == "" || d.Version < 1 || d.Version > repository.MaxResourceNumber || d.CreatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) {
		return discussion.Comment{}, discussionport.ErrUnavailable
	}
	return discussion.Comment{ID: d.ID, RepositoryID: d.RepositoryID, DiscussionID: d.DiscussionID, Body: d.Body, AuthorID: d.AuthorID, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}, nil
}

func (s *Store) topic(scope repository.ContentScope, id string) *firestore.DocumentRef {
	return s.repositoryRef(scope.ID).Collection("discussions").Doc(id)
}

// Every comment write rechecks the container and topic within the same transaction.
func (s *Store) checkThread(tx *firestore.Transaction, scope repository.ContentScope, actor, id string, permission auth.RepositoryPermission) error {
	if err := s.requirePermission(tx, scope, actor, permission); err != nil {
		return err
	}
	snap, err := tx.Get(s.topic(scope, id))
	_, err = decode(snap, err, scope.ID)
	return err
}

type commentCursor struct {
	Scope, ID string
	At        time.Time
}

func (s *Store) projectComment(ctx context.Context, tx *firestore.Transaction, scope repository.ContentScope, actor string, comment *discussion.Comment) error {
	comment.AudienceOnly = !scope.CanReadProtected
	if s.Byline == nil {
		return nil
	}
	author, err := s.Byline(tx, actor, comment.AuthorID)
	if err != nil {
		return err
	}
	comment.Author = author
	repository.RecordByline(ctx, comment.AuthorID, author)
	return nil
}

func (s *Store) ListComments(ctx context.Context, scope repository.ContentScope, actor, id, value string) (result discussion.CommentPage, err error) {
	defer func() { err = translateStoreError(err) }()
	result.Items = []discussion.Comment{}
	if !s.ready() {
		return result, discussionport.ErrUnavailable
	}
	key, err := json.Marshal([]string{s.ChannelID, scope.ID, actor, id})
	if err != nil {
		return result, err
	}
	scopeKey := firestorekey.Digest(key)
	var c commentCursor
	if value != "" {
		b, e := base64.RawURLEncoding.DecodeString(value)
		if e != nil || json.Unmarshal(b, &c) != nil || c.Scope != scopeKey || !repository.ValidResourceID(c.ID) || c.At.IsZero() {
			return result, discussion.ErrInput
		}
	}
	q := s.topic(scope, id).Collection("comments").OrderBy("createdAt", firestore.Asc).OrderBy(firestore.DocumentID, firestore.Asc)
	if c.ID != "" {
		q = q.StartAfter(c.At, c.ID)
	}

	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.checkThread(tx, scope, actor, id, auth.ViewRepositoryCollaboration); err != nil {
			return err
		}
		docs, err := tx.Documents(q.Limit(21)).GetAll()
		if err != nil {
			return err
		}
		result = discussion.CommentPage{Items: []discussion.Comment{}}
		more := len(docs) > 20
		if more {
			docs = docs[:20]
		}
		for _, snap := range docs {
			item, err := decodeComment(snap, nil, scope.ID, id)
			if err != nil {
				return err
			}
			if err := s.projectComment(ctx, tx, scope, actor, &item); err != nil {
				return err
			}
			result.Items = append(result.Items, item)
			c = commentCursor{Scope: scopeKey, ID: item.ID, At: item.CreatedAt}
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

type commentReceipt struct {
	SchemaVersion int64  `firestore:"schemaVersion"`
	PayloadHash   string `firestore:"payloadHash"`
	CommentID     string `firestore:"commentId"`
}

func (s *Store) CreateComment(ctx context.Context, scope repository.ContentScope, actor, id, key, body string) (result discussion.Comment, err error) {
	defer func() { err = translateStoreError(err) }()
	if !s.ready() {
		return result, discussionport.ErrUnavailable
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return result, err
	}
	newID, now := hex.EncodeToString(random[:]), time.Now().UTC().Truncate(time.Microsecond)
	// Explicit v1 payload encoding is independent of HTTP DTOs and server fields.
	payload, err := json.Marshal(struct {
		Version int    `json:"version"`
		Body    string `json:"body"`
	}{1, body})
	if err != nil {
		return result, err
	}
	keyScope, err := json.Marshal([]string{"discussion-comment-create", actor, key})
	if err != nil {
		return result, err
	}
	parent := s.topic(scope, id)
	receipt := parent.Collection("commentCreationReceipts").Doc(firestorekey.Digest(keyScope))
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = discussion.Comment{}
		if err := s.checkThread(tx, scope, actor, id, auth.ParticipateInDiscussions); err != nil {
			return err
		}
		snap, err := tx.Get(receipt)
		if err == nil {
			var prior commentReceipt
			if err := snap.DataTo(&prior); err != nil {
				return err
			}
			if prior.SchemaVersion != 1 || !repository.ValidResourceID(prior.CommentID) {
				return discussionport.ErrUnavailable
			}
			if prior.PayloadHash != firestorekey.Digest(payload) {
				return discussion.ErrCreationConflict
			}
			snap, err := tx.Get(parent.Collection("comments").Doc(prior.CommentID))
			result, err = decodeComment(snap, err, scope.ID, id)
			if err == discussion.ErrNotFound {
				return discussionport.ErrUnavailable
			}
			if err != nil {
				return err
			}
			if result.AuthorID != actor {
				return discussionport.ErrUnavailable
			}
			return s.projectComment(ctx, tx, scope, actor, &result)
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		result = discussion.Comment{ID: newID, RepositoryID: scope.ID, DiscussionID: id, Body: body, AuthorID: actor, Version: 1, CreatedAt: now, UpdatedAt: now}
		if err := s.projectComment(ctx, tx, scope, actor, &result); err != nil {
			return err
		}
		if err := tx.Create(parent.Collection("comments").Doc(newID), encodeComment(result)); err != nil {
			return err
		}
		return tx.Create(receipt, commentReceipt{1, firestorekey.Digest(payload), newID})
	})
	if err != nil {
		return discussion.Comment{}, err
	}
	return result, nil
}

func (s *Store) UpdateComment(ctx context.Context, scope repository.ContentScope, actor, id, commentID, body string, version int64) (result discussion.Comment, err error) {
	defer func() { err = translateStoreError(err) }()
	if !s.ready() {
		return result, discussionport.ErrUnavailable
	}
	ref := s.topic(scope, id).Collection("comments").Doc(commentID)
	now := time.Now().UTC().Truncate(time.Microsecond)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = discussion.Comment{}
		if err := s.checkThread(tx, scope, actor, id, auth.EditOwnRepositoryContent); err != nil {
			return err
		}
		snap, err := tx.Get(ref)
		current, err := decodeComment(snap, err, scope.ID, id)
		if err != nil {
			return err
		}
		result, err = discussionentity.ApplyCommentUpdate(current, actor, body, version)
		if err != nil {
			return err
		}
		if err := s.projectComment(ctx, tx, scope, actor, &result); err != nil {
			return err
		}
		if result.Version == current.Version {
			return nil
		}
		result.UpdatedAt = maxTime(now, current.UpdatedAt)
		if err := tx.Set(ref, encodeComment(result)); err != nil {
			return err
		}
		return tx.Create(ref.Collection("changes").Doc(strconv.FormatInt(result.Version, 10)), change{ActorID: actor, Version: result.Version, At: result.UpdatedAt})
	})
	if err != nil {
		return discussion.Comment{}, err
	}
	return result, nil
}
