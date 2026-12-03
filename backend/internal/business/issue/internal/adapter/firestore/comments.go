package firestore

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	issueport "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/application/port"
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

type commentDocument struct {
	SchemaVersion int64     `firestore:"schemaVersion"`
	ID            string    `firestore:"id"`
	RepositoryID  string    `firestore:"repositoryId"`
	IssueID       string    `firestore:"issueId"`
	Body          string    `firestore:"body"`
	AuthorID      string    `firestore:"authorId"`
	Version       int64     `firestore:"version"`
	CreatedAt     time.Time `firestore:"createdAt"`
	UpdatedAt     time.Time `firestore:"updatedAt"`
}

func encodeComment(c issue.Comment) commentDocument {
	return commentDocument{1, c.ID, c.RepositoryID, c.IssueID, c.Body, c.AuthorID, c.Version, c.CreatedAt, c.UpdatedAt}
}

func decodeComment(snap *firestore.DocumentSnapshot, err error, repositoryID, issueID string) (issue.Comment, error) {
	if status.Code(err) == codes.NotFound {
		return issue.Comment{}, issue.ErrNotFound
	}
	if err != nil {
		return issue.Comment{}, err
	}
	var d commentDocument
	if err := snap.DataTo(&d); err != nil {
		return issue.Comment{}, err
	}
	body, err := issueentity.NormalizeComment(d.Body)
	if err != nil || body != d.Body || d.SchemaVersion != 1 || d.ID != snap.Ref.ID || !repository.ValidResourceID(d.ID) || d.RepositoryID != repositoryID || d.IssueID != issueID || d.AuthorID == "" || d.Version < 1 || d.Version > repository.MaxResourceNumber || d.CreatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) {
		return issue.Comment{}, issueport.ErrUnavailable
	}
	return issue.Comment{ID: d.ID, RepositoryID: d.RepositoryID, IssueID: d.IssueID, Body: d.Body, AuthorID: d.AuthorID, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}, nil
}

func (s *Store) issueRef(scope repository.ContentScope, id string) *firestore.DocumentRef {
	return s.repositoryRef(scope.ID).Collection("issues").Doc(id)
}

// Every comment write rechecks the repository and issue within the same transaction.
func (s *Store) checkThread(tx *firestore.Transaction, scope repository.ContentScope, actor, id string, permission auth.RepositoryPermission) error {
	if err := s.requirePermission(tx, scope, actor, permission); err != nil {
		return err
	}
	snap, err := tx.Get(s.issueRef(scope, id))
	_, err = decode(snap, err, scope.ID)
	return err
}

type commentCursor struct {
	Scope, ID string
	At        time.Time
}

func (s *Store) projectComment(ctx context.Context, tx *firestore.Transaction, actor string, comment *issue.Comment) error {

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

func (s *Store) ListComments(ctx context.Context, scope repository.ContentScope, actor, id, value string) (result issue.CommentPage, err error) {
	defer func() { err = translateStoreError(err) }()
	result.Items = []issue.Comment{}
	if !s.ready() {
		return result, issueport.ErrUnavailable
	}
	scopeKey := firestorekey.Encode("issue-comments", s.ChannelID, scope.ID, actor, id)
	var c commentCursor
	if value != "" {
		b, e := base64.RawURLEncoding.DecodeString(value)
		if e != nil || json.Unmarshal(b, &c) != nil || c.Scope != scopeKey || !repository.ValidResourceID(c.ID) || c.At.IsZero() {
			return result, issue.ErrInput
		}
	}
	q := s.issueRef(scope, id).Collection("issueComments").OrderBy("createdAt", firestore.Asc).OrderBy(firestore.DocumentID, firestore.Asc)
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
		result = issue.CommentPage{Items: []issue.Comment{}}
		more := len(docs) > 20
		if more {
			docs = docs[:20]
		}
		for _, snap := range docs {
			item, err := decodeComment(snap, nil, scope.ID, id)
			if err != nil {
				return err
			}
			if err := s.projectComment(ctx, tx, actor, &item); err != nil {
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

func (s *Store) CreateComment(ctx context.Context, scope repository.ContentScope, actor, id, key, body string) (result issue.Comment, err error) {
	defer func() { err = translateStoreError(err) }()
	if !s.ready() {
		return result, issueport.ErrUnavailable
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return result, err
	}
	newID, now := hex.EncodeToString(random[:]), time.Now().UTC().Truncate(time.Microsecond)
	payloadHash := firestorekey.Encode("issue-comment-create-v1", body)
	parent := s.issueRef(scope, id)
	receipt := parent.Collection("issueCommentCreationReceipts").Doc(firestorekey.Encode("issue-comment-create", actor, key))
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = issue.Comment{}
		if err := s.checkThread(tx, scope, actor, id, auth.OpenIssue); err != nil {
			return err
		}
		snap, err := tx.Get(receipt)
		if err == nil {
			var prior commentReceipt
			if err := snap.DataTo(&prior); err != nil {
				return err
			}
			if prior.SchemaVersion != 1 || !repository.ValidResourceID(prior.CommentID) {
				return issueport.ErrUnavailable
			}
			if prior.PayloadHash != payloadHash {
				return issue.ErrCreationConflict
			}
			snap, err := tx.Get(parent.Collection("issueComments").Doc(prior.CommentID))
			result, err = decodeComment(snap, err, scope.ID, id)
			if err == issue.ErrNotFound {
				return issueport.ErrUnavailable
			}
			if err != nil {
				return err
			}
			if result.AuthorID != actor {
				return issueport.ErrUnavailable
			}
			return s.projectComment(ctx, tx, actor, &result)
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		result = issue.Comment{ID: newID, RepositoryID: scope.ID, IssueID: id, Body: body, AuthorID: actor, Version: 1, CreatedAt: now, UpdatedAt: now}
		if err := s.projectComment(ctx, tx, actor, &result); err != nil {
			return err
		}
		if err := tx.Create(parent.Collection("issueComments").Doc(newID), encodeComment(result)); err != nil {
			return err
		}
		return tx.Create(receipt, commentReceipt{1, payloadHash, newID})
	})
	if err != nil {
		return issue.Comment{}, err
	}
	return result, nil
}

func (s *Store) hasIssueComment(tx *firestore.Transaction, parent *firestore.DocumentRef, actor string) (bool, error) {
	docs, err := tx.Documents(parent.Collection("issueComments").Where("authorId", "==", actor).Limit(1)).GetAll()
	if err != nil || len(docs) == 0 {
		return false, err
	}
	comment, err := decodeComment(docs[0], nil, parent.Parent.Parent.ID, parent.ID)
	return err == nil && comment.AuthorID == actor, err
}
