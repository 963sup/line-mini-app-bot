package firestore

import (
	"context"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/event"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/api/iterator"
)

func (s *Store) ListQuantityChanges(ctx context.Context, r repositorydto.ContentScope, actor, token string) (page objectdto.QuantityChangePage, err error) {
	defer func() { err = normalizeStoreError(err) }()
	if !s.ready() {
		return page, objectentity.ErrUnavailable
	}
	err = s.readRepository(ctx, r, actor, func(tx *firestore.Transaction) error {
		var err error
		page, err = s.quantityChanges(tx, r, actor, token)
		return err
	})
	if err != nil {
		return objectdto.QuantityChangePage{}, err
	}
	return page, nil
}

func (s *Store) quantityChanges(tx *firestore.Transaction, r repositorydto.ContentScope, actor, token string) (page objectdto.QuantityChangePage, err error) {
	repo := s.repositoryRef(r.ID)
	q := s.Client.CollectionGroup("changes").Where("after.repositoryId", "==", r.ID).OrderBy("at", firestore.Desc).OrderBy(firestore.DocumentID, firestore.Desc)
	scope := []string{"quantity-history", s.ChannelID, r.ID, actor}
	if token != "" {
		last, ok := firestorekey.DecodeCursor(token, scope)
		id, v, found := strings.Cut(last, "/")
		version, e := strconv.ParseInt(v, 10, 64)
		if !ok || !found || !repositoryentity.ValidID(id) || e != nil || version < 2 || strconv.FormatInt(version, 10) != v {
			return page, objectentity.ErrInput
		}
		snapshot, e := tx.Get(repo.Collection("objects").Doc(id).Collection("changes").Doc(v))
		if e != nil {
			return page, e
		}
		q = q.StartAfter(snapshot)
	}
	const limit = 25
	iter := tx.Documents(q)
	defer iter.Stop()
	var last string
	scanned := 0
	for {
		snapshot, e := iter.Next()
		if e == iterator.Done {
			break
		}
		if e != nil {
			return page, e
		}
		object := snapshot.Ref.Parent.Parent
		if object == nil || object.Parent.Path != repo.Collection("objects").Path {
			continue
		}
		// Bound reads even when a repository has many name-only changes.
		if scanned == 100 || len(page.Items) == limit {
			page.NextCursor = firestorekey.EncodeCursor(scope, last)
			break
		}
		scanned++
		last = object.ID + "/" + snapshot.Ref.ID
		var c struct {
			ActorName string    `firestore:"actorName"`
			ActorID   string    `firestore:"actorId"`
			Version   int64     `firestore:"version"`
			At        time.Time `firestore:"at"`
			Before    document  `firestore:"before"`
			After     document  `firestore:"after"`
		}
		if err = snapshot.DataTo(&c); err != nil {
			return page, err
		}
		ref := repo.Collection("objects").Doc(c.After.ID).Collection("changes").Doc(strconv.FormatInt(c.Version, 10))
		if snapshot.Ref.Path != ref.Path || c.Before.RepositoryID != r.ID || c.After.RepositoryID != r.ID {
			return page, objectentity.ErrUnavailable
		}
		change, changed := event.QuantityChange(c.Before.Quantity, c.Before.Unit, c.After.Quantity, c.After.Unit)
		if !changed {
			continue
		}
		label := strings.TrimSpace(c.ActorName)
		if label == "" {
			if c.ActorID == actor {
				label = "本人"
			} else {
				label = "成員 " + firestorekey.JSONDigest([]string{s.ChannelID, r.ID, c.ActorID})[:12]
			}
		}
		page.Items = append(page.Items, objectdto.QuantityChange{ObjectID: c.After.ID, Name: c.After.Name, Version: c.Version, At: c.At, Actor: label, BeforeQuantity: change.BeforeQuantity, BeforeUnit: change.BeforeUnit, AfterQuantity: change.AfterQuantity, AfterUnit: change.AfterUnit})
	}
	return page, nil
}
