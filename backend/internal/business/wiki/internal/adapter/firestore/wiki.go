package firestore

import (
	"context"
	"fmt"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/platform/writeoutcome"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	wikiport "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/application/port"
	wikimodel "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Store struct {
	Byline           func(*firestore.Transaction, string, string) (*identity.Attribution, error)
	Client           *firestore.Client
	ChannelID        string
	AllowsRepository func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
}

func (s *Store) repositoryRef(id string) *firestore.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("repositories").Doc(id)
}

// wikiDocument retains the stored schema for current pages and revisions.
type wikiDocument struct {
	ID        string    `firestore:"id"`
	Title     string    `firestore:"title"`
	Body      string    `firestore:"body"`
	AuthorID  string    `firestore:"authorId"`
	Version   int64     `firestore:"version"`
	UpdatedAt time.Time `firestore:"updatedAt"`
}

func readWiki(snap *firestore.DocumentSnapshot, err error) (p wikimodel.Page, e error) {
	if status.Code(err) == codes.NotFound {
		return p, wikimodel.ErrNotFound
	}
	if err != nil {
		return p, err
	}
	var stored wikiDocument
	if e = snap.DataTo(&stored); e != nil {
		return p, e
	}
	return wikimodel.Page{ID: stored.ID, Title: stored.Title, Body: stored.Body, AuthorID: stored.AuthorID, Version: stored.Version, UpdatedAt: stored.UpdatedAt}, nil
}

func (s *Store) authorize(tx *firestore.Transaction, r repository.ContentScope, actor string, permission auth.RepositoryPermission) error {
	if s.AllowsRepository == nil {
		return wikimodel.ErrUnavailable
	}
	allowed, err := s.AllowsRepository(tx, r.ID, r.OwnerID, actor, permission)
	if err != nil {
		return err
	}
	if !allowed {
		return wikimodel.ErrNotFound
	}
	return nil
}

func (s *Store) GetWiki(ctx context.Context, r repository.ContentScope, actor, id string) (wikimodel.Page, error) {
	var result wikimodel.Page
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.authorize(tx, r, actor, auth.ViewRepositoryCollaboration); err != nil {
			return err
		}
		var err error
		result, err = readWiki(tx.Get(s.repositoryRef(r.ID).Collection("wikiPages").Doc(id)))
		if err != nil {
			return err
		}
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

func (s *Store) ListWiki(ctx context.Context, r repository.ContentScope, actor, id, cursor string) ([]wikimodel.Page, string, error) {
	pages := s.repositoryRef(r.ID).Collection("wikiPages")
	q := pages.OrderBy(firestore.DocumentID, firestore.Asc).Select("id", "title", "authorId", "version", "updatedAt")
	if id != "" {
		doc := pages.Doc(id)
		q = doc.Collection("revisions").OrderBy("version", firestore.Desc)
	}
	scope := []string{s.ChannelID, r.ID, actor, id}
	if cursor != "" {
		last, ok := firestorekey.DecodeCursor(cursor, scope)
		if !ok {
			return nil, "", wikimodel.ErrInput
		}
		if id == "" {
			if !repository.ValidResourceID(last) {
				return nil, "", wikimodel.ErrInput
			}
			q = q.StartAfter(last)
		} else if v, e := strconv.ParseInt(last, 10, 64); e != nil || v < 1 || fmt.Sprintf("%016d", v) != last {
			return nil, "", wikimodel.ErrInput
		} else {
			q = q.StartAfter(v)
		}
	}
	var items []wikimodel.Page
	var next string
	e := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.authorize(tx, r, actor, auth.ViewRepositoryCollaboration); err != nil {
			return err
		}
		if id != "" {
			if _, err := readWiki(tx.Get(pages.Doc(id))); err != nil {
				return err
			}
		}
		docs, err := tx.Documents(q.Limit(21)).GetAll()
		if err != nil {
			return err
		}
		next = ""
		if len(docs) > 20 {
			docs = docs[:20]
			next = firestorekey.EncodeCursor(scope, docs[19].Ref.ID)
		}
		items = make([]wikimodel.Page, 0, len(docs))
		for _, d := range docs {
			p, e := readWiki(d, nil)
			if e != nil {
				return e
			}
			if s.Byline != nil {
				p.Author, err = s.Byline(tx, actor, p.AuthorID)
				if err != nil {
					return err
				}
				repository.RecordByline(ctx, p.AuthorID, p.Author)
			}
			items = append(items, p)
		}
		return nil
	}, firestore.ReadOnly)
	return items, next, e
}

func (s *Store) WriteWiki(ctx context.Context, r repository.ContentScope, target wikiport.WriteTarget, decide wikiport.DecideWrite) (wikimodel.Page, error) {
	if s == nil || s.AllowsRepository == nil {
		return wikimodel.Page{}, wikimodel.ErrUnavailable
	}
	id := target.ID
	create := id == ""
	if create {
		id = firestorekey.Encode("wiki", target.Actor, target.CreationKey)[:32]
	}
	root := s.repositoryRef(r.ID)
	doc := root.Collection("wikiPages").Doc(id)
	names := root.Collection("wikiTitles")
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.authorize(tx, r, target.Actor, auth.WriteRepositoryContent); err != nil {
			return err
		}
		snap, e := tx.Get(doc)
		exists := e == nil
		if !exists && status.Code(e) != codes.NotFound {
			return e
		}
		var current wikimodel.Page
		if exists {
			current, e = readWiki(snap, nil)
			if e != nil {
				return e
			}
		}
		state := wikiport.WriteState{ID: id}
		if exists {
			state.Current = &current
			if create {
				first, err := readWiki(tx.Get(doc.Collection("revisions").Doc("0000000000000001")))
				if err != nil {
					return err
				}
				state.FirstRevision = &first
			}
		}
		next, changed, err := decide(state)
		if err != nil {
			return err
		}
		if !changed {
			return nil
		}
		name := names.Doc(firestorekey.Encode(strings.ToLower(next.Title)))
		oldName := names.Doc(firestorekey.Encode(strings.ToLower(current.Title)))
		if !exists || oldName.ID != name.ID {
			_, e = tx.Get(name)
			if e == nil {
				return wikimodel.ErrTitle
			}
			if status.Code(e) != codes.NotFound {
				return e
			}
			if e = tx.Create(name, map[string]string{"pageId": id}); e != nil {
				return e
			}
			if exists {
				if e = tx.Delete(oldName); e != nil {
					return e
				}
			}
		}
		stored := wikiDocument{ID: next.ID, Title: next.Title, Body: next.Body, AuthorID: next.AuthorID, Version: next.Version, UpdatedAt: next.UpdatedAt}
		if e = tx.Set(doc, stored); e != nil {
			return e
		}
		return tx.Create(doc.Collection("revisions").Doc(fmt.Sprintf("%016d", next.Version)), stored)
	})
	if err != nil {
		return wikimodel.Page{}, err
	}
	return writeoutcome.AfterCommit(s.GetWiki(ctx, r, target.Actor, id))
}
