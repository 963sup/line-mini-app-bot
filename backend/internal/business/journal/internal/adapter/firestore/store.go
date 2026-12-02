// Package firestore persists immutable journal entries and their creation receipts.
package firestore

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/journal"
	journalquery "github.com/963sup/line-mini-app-bot/internal/business/journal/internal/application/query"
	journalpolicy "github.com/963sup/line-mini-app-bot/internal/business/journal/internal/domain/entity"
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Journal references accept canonical document keys before delegating scoped reads.
var referenceKey = regexp.MustCompile(`^[0-9a-f]{32}$`)

type Store struct {
	CheckProject          func(*firestore.Transaction, string, string, string, string) error
	AllowsGroup           func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	ObjectName, SpaceName func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
	AllowsRepository      func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	Client                *firestore.Client
	Channel               string
	journalquery.ReferenceCatalog
}
type record struct {
	Payload string `firestore:"payload"`
	Order   string `firestore:"order"`
}
type receipt struct {
	Group      string `firestore:"groupId"`
	Repository string `firestore:"repositoryId,omitempty"`
	Hash       string `firestore:"hash"`
}

func (s *Store) root() *firestore.DocumentRef { return s.Client.Collection("channels").Doc(s.Channel) }

func (s *Store) entries(group string) *firestore.CollectionRef {
	return s.root().Collection("journalGroups").Doc(group).Collection("entries")
}

func (s *Store) repositoryEntries(id string) *firestore.CollectionRef {
	return s.root().Collection("journalRepositories").Doc(id).Collection("entries")
}

func missing(e error) error {
	if status.Code(e) == codes.NotFound || errors.Is(e, projectcontract.ErrNotFound) {
		return journal.ErrNotFound
	}
	return e
}

func (s *Store) group(ctx context.Context, actor, group string) error {
	visible, err := s.Groups.VisibleGroup(ctx, actor, group)
	if err != nil {
		return missing(err)
	}
	if !visible {
		return journal.ErrNotFound
	}
	return nil
}

func (s *Store) repositoryOwner(ctx context.Context, actor, id string) (string, string, error) {
	_, kind, owner, found, err := s.LookupRepository(ctx, actor, id)
	if err != nil {
		return "", "", err
	}
	if !found {
		return "", "", journal.ErrNotFound
	}
	return kind, owner, nil
}

func (s *Store) checkReferenceAccess(ctx context.Context, actor, ownerType, group string, r journal.Reference) error {
	switch r.Kind {
	case "repository":
		kind, owner, e := s.repositoryOwner(ctx, actor, r.ID)
		if e != nil {
			return missing(e)
		}
		if kind == ownerType && owner == group {
			return nil
		}
	case "project":
		owner, e := s.LookupVisibleProjectOwnerID(ctx, actor, ownerType, group, r.ID)
		if e != nil {
			return missing(e)
		}
		if owner == group {
			return nil
		}
	}
	return journal.ErrNotFound
}

func (s *Store) applyWorkReferenceChecks(ctx context.Context, actor, ownerType, owner string, d journal.Draft, redact bool, cache map[journal.Reference]error) error {
	for _, rows := range [][]journal.Work{d.Today, d.Tomorrow} {
		for i := range rows {
			work := &rows[i]
			if work.Reference == nil {
				continue
			}
			r := *work.Reference
			err, ok := cache[r]
			if !ok {
				if d.RepositoryID != "" && r.Kind == "repository" && r.ID != d.RepositoryID {
					err = journal.ErrNotFound
				} else {
					err = s.checkReferenceAccess(ctx, actor, ownerType, owner, r)
				}
				cache[r] = err
			}
			if err := journalpolicy.ApplyReferenceCheck(work, err, redact); err != nil {
				return err
			}
		}
	}
	return nil
}

// snapshotWork checks repository-scoped sources and captures names in the publish transaction.
func (s *Store) snapshotWork(tx *firestore.Transaction, w *journal.Work) error {
	if w.ObjectID == "" && len(w.SpaceIDs) == 0 {
		return nil
	}
	if w.Reference == nil || w.Reference.Kind != "repository" || len(w.SpaceIDs) > 20 {
		return journal.ErrInput
	}
	rid := w.Reference.ID
	var err error
	if w.ObjectID != "" {
		if !referenceKey.MatchString(w.ObjectID) {
			return journal.ErrInput
		}
		if s.ObjectName == nil {
			return journal.ErrUnavailable
		}
		w.ObjectName, err = s.ObjectName(tx, s.root(), rid, w.ObjectID)
		if err != nil {
			return missing(err)
		}
	}
	w.SpaceNames = nil
	seen := map[string]bool{}
	for _, id := range w.SpaceIDs {
		if !referenceKey.MatchString(id) || seen[id] {
			return journal.ErrInput
		}
		seen[id] = true
		if s.SpaceName == nil {
			return journal.ErrUnavailable
		}
		name, err := s.SpaceName(tx, s.root(), rid, id)
		if err != nil {
			return missing(err)
		}
		w.SpaceNames = append(w.SpaceNames, name)
	}
	return nil
}

func (s *Store) Create(ctx context.Context, actorID, idempotencyKey string, d journal.Draft) (journal.Entry, error) {
	if d.GroupID != "" || !referenceKey.MatchString(d.RepositoryID) {
		return journal.Entry{}, journal.ErrInput
	}
	if s.AllowsRepository == nil {
		return journal.Entry{}, journal.ErrUnavailable
	}
	kind, owner, e := s.repositoryOwner(ctx, actorID, d.RepositoryID)
	if e != nil {
		return journal.Entry{}, missing(e)
	}
	if e := s.applyWorkReferenceChecks(ctx, actorID, kind, owner, d, false, map[journal.Reference]error{}); e != nil {
		return journal.Entry{}, e
	}
	entryID := firestorekey.Digest([]byte(actorID + "\x00" + idempotencyKey))[:32]
	body, e := json.Marshal(draftData(d))
	if e != nil {
		return journal.Entry{}, e
	}
	claim := receipt{Repository: d.RepositoryID, Hash: firestorekey.Digest(body)}
	entry := journal.Entry{Draft: d, ID: entryID, CreatorID: actorID, CreatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	order := d.WorkDate.Format(time.DateOnly) + "/" + entry.CreatedAt.Format("20060102T150405.000000Z") + "/" + entryID
	target := s.repositoryEntries(d.RepositoryID).Doc(entryID)
	locator := s.root().Collection("journalReceipts").Doc(entryID)
	e = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		active, err := s.AllowsRepository(tx, d.RepositoryID, owner, actorID, auth.WriteRepositoryContent)
		if err != nil {
			return missing(err)
		}
		if !active {
			return journal.ErrNotFound
		}
		// A receipt replay must pass the same current reference checks as a new publication.
		checked := map[string]bool{}
		for _, rows := range [][]journal.Work{d.Today, d.Tomorrow} {
			for _, work := range rows {
				ref := work.Reference
				if ref == nil || ref.Kind != "project" || checked[ref.ID] {
					continue
				}
				if s.CheckProject == nil {
					return journal.ErrUnavailable
				}
				if err := s.CheckProject(tx, actorID, kind, owner, ref.ID); err != nil {
					return missing(err)
				}
				checked[ref.ID] = true
			}
		}
		prev, e := tx.Get(locator)
		if e == nil {
			var saved receipt
			if e = prev.DataTo(&saved); e != nil {
				return e
			}
			if saved != claim {
				return journal.ErrConflict
			}
			snap, e := tx.Get(target)
			if e != nil {
				return e
			}
			entry, _, e = decode(snap)
			return e
		}
		if status.Code(e) != codes.NotFound {
			return e
		}
		// Copy rows so retries never mutate the caller's draft or its request hash.
		entry.Today = append([]journal.Work(nil), d.Today...)
		entry.Tomorrow = append([]journal.Work(nil), d.Tomorrow...)
		for _, rows := range [][]journal.Work{entry.Today, entry.Tomorrow} {
			for i := range rows {
				if e = s.snapshotWork(tx, &rows[i]); e != nil {
					return e
				}
			}
		}
		payload, e := json.Marshal(entryData(entry))
		if e != nil {
			return e
		}
		if e = tx.Create(locator, claim); e != nil {
			return e
		}
		return tx.Create(target, record{Payload: string(payload), Order: order})
	})
	if e != nil {
		return journal.Entry{}, e
	}
	return entry, nil
}

func decode(snap *firestore.DocumentSnapshot) (journal.Entry, string, error) {
	var row record
	var item journal.Entry
	if e := snap.DataTo(&row); e != nil {
		return item, "", e
	}
	var payload entryPayload
	if err := json.Unmarshal([]byte(row.Payload), &payload); err != nil {
		return item, "", err
	}
	parent := snap.Ref.Parent.Parent
	if parent == nil || payload.ID != snap.Ref.ID {
		return item, "", journal.ErrNotFound
	}
	switch parent.Parent.ID {
	case "journalGroups":
		if payload.GroupID != parent.ID || payload.RepositoryID != "" {
			return item, "", journal.ErrNotFound
		}
	case "journalRepositories":
		if payload.RepositoryID != parent.ID || payload.GroupID != "" {
			return item, "", journal.ErrNotFound
		}
	default:
		return item, "", journal.ErrNotFound
	}
	return payload.model(), row.Order, nil
}

func (s *Store) readRepository(ctx context.Context, id, owner, actor string, read func(*firestore.Transaction) error) error {
	if s.AllowsRepository == nil {
		return journal.ErrUnavailable
	}
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		allowed, err := s.AllowsRepository(tx, id, owner, actor, auth.ViewRepository)
		if err != nil {
			return missing(err)
		}
		if !allowed {
			return journal.ErrNotFound
		}
		return read(tx)
	}, firestore.ReadOnly)
}

func (s *Store) readGroup(ctx context.Context, actor, id string, read func(*firestore.Transaction) error) error {
	if s.AllowsGroup == nil {
		return journal.ErrUnavailable
	}
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		allowed, err := s.AllowsGroup(tx, s.root(), actor, id)
		if err != nil {
			return missing(err)
		}
		if !allowed {
			return journal.ErrNotFound
		}
		return read(tx)
	}, firestore.ReadOnly)
}

func (s *Store) Get(ctx context.Context, actor, id string) (journal.Entry, error) {
	locator, e := s.root().Collection("journalReceipts").Doc(id).Get(ctx)
	if e != nil {
		return journal.Entry{}, missing(e)
	}
	var r receipt
	if e = locator.DataTo(&r); e != nil {
		return journal.Entry{}, e
	}
	var entries *firestore.CollectionRef
	ownerType, owner := "", r.Group
	if r.Repository != "" {
		kind, repositoryOwner, err := s.repositoryOwner(ctx, actor, r.Repository)
		if err != nil {
			return journal.Entry{}, missing(err)
		}
		ownerType, owner = kind, repositoryOwner
		entries = s.repositoryEntries(r.Repository)
	} else {
		if e = s.group(ctx, actor, r.Group); e != nil {
			return journal.Entry{}, e
		}
		entries = s.entries(r.Group)
	}
	var snap *firestore.DocumentSnapshot
	if r.Repository != "" {
		e = s.readRepository(ctx, r.Repository, owner, actor, func(tx *firestore.Transaction) error {
			var err error
			snap, err = tx.Get(entries.Doc(id))
			return err
		})
	} else {
		e = s.readGroup(ctx, actor, r.Group, func(tx *firestore.Transaction) error {
			var err error
			snap, err = tx.Get(entries.Doc(id))
			return err
		})
	}
	if e != nil {
		return journal.Entry{}, missing(e)
	}
	item, _, e := decode(snap)
	if e == nil {
		e = s.applyWorkReferenceChecks(ctx, actor, ownerType, owner, item.Draft, true, map[journal.Reference]error{})
	}
	return item, e
}

func (s *Store) List(ctx context.Context, actor string, f journal.Filter) (journal.Page, error) {
	const size = 20
	scopeKey := actor + "\x00" + f.GroupID + "\x00" + f.WorkDate
	ownerType, owner := "", ""
	if f.RepositoryID != "" {
		if f.GroupID != "" || !referenceKey.MatchString(f.RepositoryID) {
			return journal.Page{}, journal.ErrInput
		}
		kind, repositoryOwner, err := s.repositoryOwner(ctx, actor, f.RepositoryID)
		if err != nil {
			return journal.Page{}, missing(err)
		}
		ownerType, owner = kind, repositoryOwner
		scopeKey += "\x00" + f.RepositoryID
	}
	scope := firestorekey.Digest([]byte(scopeKey)) + "/"
	after := ""
	if f.Cursor != "" {
		raw, e := base64.RawURLEncoding.DecodeString(f.Cursor)
		if e != nil || !strings.HasPrefix(string(raw), scope) {
			return journal.Page{}, journal.ErrInput
		}
		after = strings.TrimPrefix(string(raw), scope)
	}
	collections := []*firestore.CollectionRef{}
	if f.RepositoryID != "" {
		collections = append(collections, s.repositoryEntries(f.RepositoryID))
	} else if f.GroupID != "" {
		if e := s.group(ctx, actor, f.GroupID); e != nil {
			return journal.Page{}, e
		}
		collections = append(collections, s.entries(f.GroupID))
	} else {
		cursor := ""
		for {
			ids, next, e := s.Groups.VisibleGroupIDs(ctx, actor, cursor)
			if e != nil {
				return journal.Page{}, e
			}
			for _, id := range ids {
				collections = append(collections, s.entries(id))
			}
			cursor = next
			if cursor == "" {
				break
			}
		}
	}
	type ordered struct {
		item  journal.Entry
		order string
	}
	rows := []ordered{}
	for _, entries := range collections {
		q := entries.OrderBy("order", firestore.Desc).Limit(size + 1)
		if f.WorkDate != "" {
			q = q.Where("order", ">=", f.WorkDate+"/").Where("order", "<", f.WorkDate+"0")
		}
		if after != "" {
			q = q.StartAfter(after)
		}
		var snaps []*firestore.DocumentSnapshot
		var e error
		if f.RepositoryID != "" {
			e = s.readRepository(ctx, f.RepositoryID, owner, actor, func(tx *firestore.Transaction) error {
				var err error
				snaps, err = tx.Documents(q).GetAll()
				return err
			})
		} else {
			e = s.readGroup(ctx, actor, entries.Parent.ID, func(tx *firestore.Transaction) error {
				var err error
				snaps, err = tx.Documents(q).GetAll()
				return err
			})
			if f.GroupID == "" && errors.Is(e, journal.ErrNotFound) {
				continue
			}
		}
		if e != nil {
			return journal.Page{}, e
		}
		for _, snap := range snaps {
			item, order, e := decode(snap)
			if e != nil {
				return journal.Page{}, e
			}
			rows = append(rows, ordered{item, order})
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].order > rows[j].order })
		if len(rows) > size+1 {
			rows = rows[:size+1]
		}
	}
	page := journal.Page{}
	if len(rows) > size {
		page.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(scope + rows[size-1].order))
		rows = rows[:size]
	}
	caches := map[string]map[journal.Reference]error{}
	for _, r := range rows {
		g := r.item.GroupID
		if f.RepositoryID != "" {
			g = owner
		}
		if caches[g] == nil {
			caches[g] = map[journal.Reference]error{}
		}
		if e := s.applyWorkReferenceChecks(ctx, actor, ownerType, g, r.item.Draft, true, caches[g]); e != nil {
			return journal.Page{}, e
		}
		page.Items = append(page.Items, r.item)
	}
	return page, nil
}
