package firestore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/milestone"
	"github.com/963sup/line-mini-app-bot/internal/platform/writeoutcome"
	"strconv"
	"time"

	"cloud.google.com/go/firestore"

	milestonedomain "github.com/963sup/line-mini-app-bot/internal/business/milestone/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	firestoreutil "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Store struct {
	Byline           func(*firestore.Transaction, string, string) (*identity.Attribution, error)
	Client           *firestore.Client
	ChannelID        string
	AllowsRepository func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	CountIssues      func(*firestore.Transaction, *firestore.DocumentRef, string) (repository.IssueCounts, error)
}

func (s *Store) repositoryRef(id string) *firestore.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("repositories").Doc(id)
}

func (s *Store) ready() bool {
	return s != nil && s.Client != nil && s.ChannelID != "" && s.AllowsRepository != nil
}

type milestoneDocument struct {
	SchemaVersion int64     `firestore:"schemaVersion"`
	ID            string    `firestore:"id"`
	RepositoryID  string    `firestore:"repositoryId"`
	Title         string    `firestore:"title"`
	Body          string    `firestore:"body"`
	CreatorID     string    `firestore:"creatorId"`
	Version       int64     `firestore:"version"`
	CreatedAt     time.Time `firestore:"createdAt"`
	UpdatedAt     time.Time `firestore:"updatedAt"`
	State         string    `firestore:"state"`
	DueDate       string    `firestore:"dueDate"`
}

func encodeMilestone(i milestone.Milestone) milestoneDocument {
	return milestoneDocument{SchemaVersion: 1, ID: i.ID, RepositoryID: i.RepositoryID, Title: i.Title, Body: i.Body, CreatorID: i.CreatorID, Version: i.Version, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt, State: i.State, DueDate: i.DueDate}
}

func decodeMilestone(snap *firestore.DocumentSnapshot, err error, rid string) (milestone.Milestone, error) {
	if status.Code(err) == codes.NotFound {
		return milestone.Milestone{}, milestonedomain.ErrNotFound
	}
	if err != nil {
		return milestone.Milestone{}, err
	}
	var d milestoneDocument
	if e := snap.DataTo(&d); e != nil {
		return milestone.Milestone{}, e
	}
	c, e := milestonedomain.Normalize(milestone.Content{Title: d.Title, Body: d.Body, DueDate: d.DueDate})
	if e != nil || d.SchemaVersion != 1 || d.ID != snap.Ref.ID || !repository.ValidResourceID(d.ID) || d.RepositoryID != rid || c.Title != d.Title || c.Body != d.Body || d.CreatorID == "" || d.Version < 1 || d.Version > repository.MaxResourceNumber || d.CreatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) || !milestonedomain.ValidState(d.State) {
		return milestone.Milestone{}, milestonedomain.ErrUnavailable
	}
	return milestone.Milestone{ID: d.ID, RepositoryID: d.RepositoryID, Title: d.Title, Body: d.Body, CreatorID: d.CreatorID, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, State: d.State, DueDate: d.DueDate}, nil
}

func applyMilestoneCursor(q firestore.Query, token string, scope any) (firestore.Query, error) {
	if token != "" {
		last, ok := firestorekey.DecodeCursor(token, scope)
		if !ok || !repository.ValidResourceID(last) {
			return q, milestonedomain.ErrInput
		}
		q = q.StartAfter(last)
	}
	return q.Limit(21), nil
}

func (s *Store) GetMilestone(ctx context.Context, r repository.ContentScope, actor, id string) (result milestone.Milestone, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, milestonedomain.ErrUnavailable
	}
	err = s.readMilestones(ctx, r, actor, func(tx *firestore.Transaction, canEdit bool) error {
		snap, e := tx.Get(s.repositoryRef(r.ID).Collection("milestones").Doc(id))
		result, e = decodeMilestone(snap, e, r.ID)
		if e != nil {
			return e
		}
		if s.Byline != nil {
			result.Author, e = s.Byline(tx, actor, result.CreatorID)
			if e != nil {
				return e
			}
			repository.RecordByline(ctx, result.CreatorID, result.Author)
		}
		result.CanEdit = canEdit
		return s.loadMilestoneIssueCounts(tx, r, &result)
	})
	if err != nil {
		return milestone.Milestone{}, err
	}
	return result, nil
}

func (s *Store) ListMilestones(ctx context.Context, r repository.ContentScope, actor, token string) (result milestone.Page, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	result.Items = []milestone.Milestone{}
	if !s.ready() {
		return result, milestonedomain.ErrUnavailable
	}
	scope := []string{s.ChannelID, r.ID, actor}
	q, e := applyMilestoneCursor(s.repositoryRef(r.ID).Collection("milestones").OrderBy(firestore.DocumentID, firestore.Asc), token, scope)
	if e != nil {
		return result, e
	}
	err = s.readMilestones(ctx, r, actor, func(tx *firestore.Transaction, canEdit bool) error {
		result = milestone.Page{Items: []milestone.Milestone{}}
		snaps, e := tx.Documents(q).GetAll()
		if e != nil {
			return e
		}
		more := len(snaps) > 20
		if more {
			snaps = snaps[:20]
		}
		for _, snap := range snaps {
			i, e := decodeMilestone(snap, nil, r.ID)
			if e != nil {
				return e
			}
			if e := s.loadMilestoneIssueCounts(tx, r, &i); e != nil {
				return e
			}
			if s.Byline != nil {
				i.Author, e = s.Byline(tx, actor, i.CreatorID)
				if e != nil {
					return e
				}
				repository.RecordByline(ctx, i.CreatorID, i.Author)
			}
			i.CanEdit = canEdit
			result.Items = append(result.Items, i)
		}
		if more {
			result.NextCursor = firestorekey.EncodeCursor(scope, snaps[len(snaps)-1].Ref.ID)
		}
		return nil
	})
	if err != nil {
		return milestone.Page{}, err
	}
	return result, nil
}

type milestoneReceipt struct {
	ID            string `firestore:"id"`
	PayloadHash   string `firestore:"payloadHash"`
	SchemaVersion int64  `firestore:"schemaVersion"`
}

func (s *Store) CreateMilestone(ctx context.Context, r repository.ContentScope, actor, key string, c milestone.Content) (result milestone.Milestone, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, milestonedomain.ErrUnavailable
	}
	var random [16]byte
	if _, e := rand.Read(random[:]); e != nil {
		return result, e
	}
	id := hex.EncodeToString(random[:])
	now := time.Now().UTC().Truncate(time.Microsecond)
	payload := firestorekey.JSONDigest(struct {
		Version int    `json:"version"`
		Title   string `json:"title"`
		Body    string `json:"body"`
		DueDate string `json:"dueDate"`
	}{1, c.Title, c.Body, c.DueDate})
	parent := s.repositoryRef(r.ID)
	receipt := parent.Collection("milestonesCreationReceipts").Doc(firestorekey.JSONDigest([]string{actor, key}))
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		allowed, err := s.AllowsRepository(tx, r.ID, r.OwnerID, actor, auth.ManageMilestones)
		if err != nil {
			return err
		}
		if !allowed {
			return milestonedomain.ErrNotFound
		}
		snap, e := tx.Get(receipt)
		if e == nil {
			var d milestoneReceipt
			if e := snap.DataTo(&d); e != nil {
				return e
			}
			if d.SchemaVersion != 1 || !repository.ValidResourceID(d.ID) {
				return milestonedomain.ErrUnavailable
			}
			if d.PayloadHash != payload {
				return milestonedomain.ErrCreationConflict
			}
			id = d.ID
			return nil
		}
		if status.Code(e) != codes.NotFound {
			return e
		}
		i := milestone.Milestone{ID: id, RepositoryID: r.ID, Title: c.Title, Body: c.Body, CreatorID: actor, Version: 1, CreatedAt: now, UpdatedAt: now, State: "open", DueDate: c.DueDate}
		if e := tx.Create(parent.Collection("milestones").Doc(id), encodeMilestone(i)); e != nil {
			return e
		}
		return tx.Create(receipt, milestoneReceipt{id, payload, 1})
	})
	if err != nil {
		return result, err
	}
	return writeoutcome.AfterCommit(s.GetMilestone(ctx, r, actor, id))
}

type milestoneChange struct {
	ActorID string    `firestore:"actorId"`
	Version int64     `firestore:"version"`
	At      time.Time `firestore:"at"`
	Action  string    `firestore:"action"`
}

func writeMilestoneChange(tx *firestore.Transaction, ref *firestore.DocumentRef, current, result milestone.Milestone, actor, action string) error {
	if result.Version == current.Version {
		return nil
	}
	result.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if result.UpdatedAt.Before(current.UpdatedAt) {
		result.UpdatedAt = current.UpdatedAt
	}
	if e := tx.Set(ref, encodeMilestone(result)); e != nil {
		return e
	}
	return tx.Create(ref.Collection("changes").Doc(strconv.FormatInt(result.Version, 10)), milestoneChange{actor, result.Version, result.UpdatedAt, action})
}

func (s *Store) UpdateMilestone(ctx context.Context, r repository.ContentScope, actor, id string, input milestone.Update) (result milestone.Milestone, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, milestonedomain.ErrUnavailable
	}
	ref := s.repositoryRef(r.ID).Collection("milestones").Doc(id)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		allowed, err := s.AllowsRepository(tx, r.ID, r.OwnerID, actor, auth.ManageMilestones)
		if err != nil {
			return err
		}
		if !allowed {
			return milestonedomain.ErrNotFound
		}
		snap, e := tx.Get(ref)
		current, e := decodeMilestone(snap, e, r.ID)
		if e != nil {
			return e
		}
		updated, e := milestonedomain.ApplyUpdate(current, input)
		if e != nil {
			return e
		}
		return writeMilestoneChange(tx, ref, current, updated, actor, "update")
	})
	if err != nil {
		return result, err
	}
	return writeoutcome.AfterCommit(s.GetMilestone(ctx, r, actor, id))
}

func (s *Store) readMilestones(ctx context.Context, r repository.ContentScope, actor string, read func(*firestore.Transaction, bool) error) error {
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		allowed, err := s.AllowsRepository(tx, r.ID, r.OwnerID, actor, auth.ViewRepositoryCollaboration)
		if err != nil {
			return err
		}
		if !allowed {
			return milestonedomain.ErrNotFound
		}
		canEdit, err := s.AllowsRepository(tx, r.ID, r.OwnerID, actor, auth.ManageMilestones)
		if err != nil {
			return err
		}
		return read(tx, canEdit)
	}, firestore.ReadOnly)
}

func (s *Store) loadMilestoneIssueCounts(tx *firestore.Transaction, r repository.ContentScope, result *milestone.Milestone) error {
	if s.CountIssues == nil {
		return milestonedomain.ErrUnavailable
	}
	counts, err := s.CountIssues(tx, s.repositoryRef(r.ID), result.ID)
	if err != nil {
		return err
	}
	milestonedomain.SetIssueCounts(result, counts.Open, counts.InProgress, counts.Completed)
	return nil
}

// MilestoneExists reads within the caller's update transaction.
func (s *Store) MilestoneExists(tx *firestore.Transaction, repositoryID, id string) (bool, error) {
	if !s.ready() {
		return false, nil
	}
	snap, e := tx.Get(s.repositoryRef(repositoryID).Collection("milestones").Doc(id))
	_, e = decodeMilestone(snap, e, repositoryID)
	if errors.Is(e, milestonedomain.ErrNotFound) {
		return false, nil
	}
	return e == nil, e
}

func CountRepositoryMilestones(tx *firestore.Transaction, parent *firestore.DocumentRef) (int64, error) {
	rows, err := tx.Documents(parent.Collection("milestones").Select("id", "repositoryId", "schemaVersion")).GetAll()
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		var doc milestoneDocument
		if err := row.DataTo(&doc); err != nil {
			return 0, err
		}
		if doc.SchemaVersion != 1 || row.Ref.ID != doc.ID || doc.RepositoryID != parent.ID {
			return 0, milestonedomain.ErrUnavailable
		}
	}
	return int64(len(rows)), nil
}
