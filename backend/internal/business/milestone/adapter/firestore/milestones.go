package firestore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	db "cloud.google.com/go/firestore"
	issuedto "github.com/963sup/line-mini-app-bot/internal/business/issue/application/dto"
	milestonedto "github.com/963sup/line-mini-app-bot/internal/business/milestone/application/dto"
	milestonemodel "github.com/963sup/line-mini-app-bot/internal/business/milestone/domain"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/963sup/line-mini-app-bot/internal/platform/grpcstatus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Store struct {
	Client        *db.Client
	ChannelID     string
	CanContribute func(*db.Transaction, string, string, string) (bool, error)
	CountIssues   func(func(db.Query) *db.DocumentIterator, *db.DocumentRef, string) (issuedto.StateCounts, error)
}

func (s *Store) repositoryRef(id string) *db.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection("repositories").Doc(id)
}
func (s *Store) ready() bool {
	return s != nil && s.Client != nil && s.ChannelID != "" && s.CanContribute != nil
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

func encodeMilestone(i milestonemodel.Milestone) milestoneDocument {
	return milestoneDocument{SchemaVersion: 1, ID: i.ID, RepositoryID: i.RepositoryID, Title: i.Title, Body: i.Body, CreatorID: i.CreatorID, Version: i.Version, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt, State: i.State, DueDate: i.DueDate}
}

func decodeMilestone(snap *db.DocumentSnapshot, err error, rid string) (milestonemodel.Milestone, error) {
	if status.Code(err) == codes.NotFound {
		return milestonemodel.Milestone{}, milestonemodel.ErrNotFound
	}
	if err != nil {
		return milestonemodel.Milestone{}, err
	}
	var d milestoneDocument
	if e := snap.DataTo(&d); e != nil {
		return milestonemodel.Milestone{}, e
	}
	c, e := milestonemodel.Normalize(milestonemodel.Content{Title: d.Title, Body: d.Body, DueDate: d.DueDate})
	if e != nil || d.SchemaVersion != 1 || d.ID != snap.Ref.ID || !repositoryDomainEntity.ValidID(d.ID) || d.RepositoryID != rid || c.Title != d.Title || c.Body != d.Body || d.CreatorID == "" || d.Version < 1 || d.Version > repositoryDomainEntity.MaxResourceNumber || d.CreatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) || (d.State != "open" && d.State != "completed") {
		return milestonemodel.Milestone{}, milestonemodel.ErrUnavailable
	}
	return milestonemodel.Milestone{ID: d.ID, RepositoryID: d.RepositoryID, Title: d.Title, Body: d.Body, CreatorID: d.CreatorID, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, State: d.State, DueDate: d.DueDate}, nil
}

func applyMilestoneCursor(q db.Query, token string, scope any) (db.Query, error) {
	if token != "" {
		last, ok := firestorekey.DecodeCursor(token, scope)
		if !ok || !repositoryDomainEntity.ValidID(last) {
			return q, milestonemodel.ErrInput
		}
		q = q.StartAfter(last)
	}
	return q.Limit(21), nil
}

func (s *Store) GetMilestone(ctx context.Context, r repositoryDomainEntity.Repository, id string) (result milestonemodel.Milestone, err error) {
	defer func() { err = grpcstatus.NormalizeContextError(err) }()
	if !s.ready() {
		return result, milestonemodel.ErrUnavailable
	}
	snap, e := s.repositoryRef(r.ID).Collection("milestones").Doc(id).Get(ctx)
	result, err = decodeMilestone(snap, e, r.ID)
	if err == nil {
		err = s.loadMilestoneIssueCounts(ctx, r, &result)
	}
	return
}

func (s *Store) ListMilestones(ctx context.Context, r repositoryDomainEntity.Repository, actor, token string) (result milestonedto.Page, err error) {
	defer func() { err = grpcstatus.NormalizeContextError(err) }()
	result.Items = []milestonemodel.Milestone{}
	if !s.ready() {
		return result, milestonemodel.ErrUnavailable
	}
	scope := []string{s.ChannelID, r.ID, actor}
	q, e := applyMilestoneCursor(s.repositoryRef(r.ID).Collection("milestones").OrderBy(db.DocumentID, db.Asc), token, scope)
	if e != nil {
		return result, e
	}
	snaps, e := q.Documents(ctx).GetAll()
	if e != nil {
		return result, e
	}
	more := len(snaps) > 20
	if more {
		snaps = snaps[:20]
	}
	for _, snap := range snaps {
		i, e := decodeMilestone(snap, nil, r.ID)
		if e != nil {
			return milestonedto.Page{}, e
		}
		if e := s.loadMilestoneIssueCounts(ctx, r, &i); e != nil {
			return milestonedto.Page{}, e
		}
		result.Items = append(result.Items, i)
	}
	if more {
		result.NextCursor = firestorekey.EncodeCursor(scope, snaps[len(snaps)-1].Ref.ID)
	}
	return result, nil
}

type milestoneReceipt struct {
	ID            string `firestore:"id"`
	PayloadHash   string `firestore:"payloadHash"`
	SchemaVersion int64  `firestore:"schemaVersion"`
}

func (s *Store) CreateMilestone(ctx context.Context, r repositoryDomainEntity.Repository, actor, key string, c milestonemodel.Content) (result milestonemodel.Milestone, err error) {
	defer func() { err = grpcstatus.NormalizeContextError(err) }()
	if !s.ready() {
		return result, milestonemodel.ErrUnavailable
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
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *db.Transaction) error {
		allowed, err := s.CanContribute(tx, r.ID, r.OwnerID, actor)
		if err != nil {
			return err
		}
		if !allowed {
			return milestonemodel.ErrNotFound
		}
		snap, e := tx.Get(receipt)
		if e == nil {
			var d milestoneReceipt
			if e := snap.DataTo(&d); e != nil {
				return e
			}
			if d.SchemaVersion != 1 || !repositoryDomainEntity.ValidID(d.ID) {
				return milestonemodel.ErrUnavailable
			}
			if d.PayloadHash != payload {
				return milestonemodel.ErrCreationConflict
			}
			id = d.ID
			return nil
		}
		if status.Code(e) != codes.NotFound {
			return e
		}
		i := milestonemodel.Milestone{ID: id, RepositoryID: r.ID, Title: c.Title, Body: c.Body, CreatorID: actor, Version: 1, CreatedAt: now, UpdatedAt: now, State: "open", DueDate: c.DueDate}
		if e := tx.Create(parent.Collection("milestones").Doc(id), encodeMilestone(i)); e != nil {
			return e
		}
		return tx.Create(receipt, milestoneReceipt{id, payload, 1})
	})
	if err != nil {
		return result, err
	}
	return s.GetMilestone(ctx, r, id)
}

type milestoneChange struct {
	ActorID string    `firestore:"actorId"`
	Version int64     `firestore:"version"`
	At      time.Time `firestore:"at"`
	Action  string    `firestore:"action"`
}

func writeMilestoneChange(tx *db.Transaction, ref *db.DocumentRef, current, result milestonemodel.Milestone, actor, action string) error {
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

func (s *Store) UpdateMilestone(ctx context.Context, r repositoryDomainEntity.Repository, actor, id string, input milestonemodel.Update) (result milestonemodel.Milestone, err error) {
	defer func() { err = grpcstatus.NormalizeContextError(err) }()
	if !s.ready() {
		return result, milestonemodel.ErrUnavailable
	}
	ref := s.repositoryRef(r.ID).Collection("milestones").Doc(id)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *db.Transaction) error {
		allowed, err := s.CanContribute(tx, r.ID, r.OwnerID, actor)
		if err != nil {
			return err
		}
		if !allowed {
			return milestonemodel.ErrNotFound
		}
		snap, e := tx.Get(ref)
		current, e := decodeMilestone(snap, e, r.ID)
		if e != nil {
			return e
		}
		updated, e := milestonemodel.ApplyUpdate(current, actor, input)
		if e != nil {
			return e
		}
		return writeMilestoneChange(tx, ref, current, updated, actor, "update")
	})
	if err != nil {
		return result, err
	}
	return s.GetMilestone(ctx, r, id)
}

func (s *Store) loadMilestoneIssueCounts(ctx context.Context, r repositoryDomainEntity.Repository, result *milestonemodel.Milestone) error {
	if s.CountIssues == nil {
		return milestonemodel.ErrUnavailable
	}
	counts, err := s.CountIssues(func(q db.Query) *db.DocumentIterator { return q.Documents(ctx) }, s.repositoryRef(r.ID), result.ID)
	if err != nil {
		return err
	}
	result.IssueCount = counts.Open + counts.InProgress + counts.Completed
	result.CompletedIssueCount = counts.Completed
	return nil
}

// ValidateMilestoneID reads within the caller's update transaction.
func (s *Store) ValidateMilestoneID(_ context.Context, tx *db.Transaction, r repositoryDomainEntity.Repository, id string) error {
	if !s.ready() {
		return repositoryDomainEntity.ErrNotFound
	}
	snap, e := tx.Get(s.repositoryRef(r.ID).Collection("milestones").Doc(id))
	_, e = decodeMilestone(snap, e, r.ID)
	if errors.Is(e, milestonemodel.ErrNotFound) {
		return repositoryDomainEntity.ErrNotFound
	}
	return e
}

func CountRepositoryMilestones(tx *db.Transaction, parent *db.DocumentRef) (int64, error) {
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
			return 0, milestonemodel.ErrUnavailable
		}
	}
	return int64(len(rows)), nil
}
