package firestore

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
	labeldomain "github.com/963sup/line-mini-app-bot/internal/business/label/domain"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	repostats "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity/statistics"
)

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	issuedto "github.com/963sup/line-mini-app-bot/internal/business/issue/application/dto"
	issueport "github.com/963sup/line-mini-app-bot/internal/business/issue/application/port"
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/domain/entity"
	issuepolicy "github.com/963sup/line-mini-app-bot/internal/business/issue/domain/policy"

	firestoreutil "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Numberer interface {
	CreateNumberedResource(context.Context, repositoryentity.NumberedCreation, func(context.Context, *firestore.Transaction, repositoryentity.NumberedResource) error) (repositoryentity.NumberedResource, error)
}
type Store struct {
	AllowsRepository func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	Client           *firestore.Client
	ChannelID        string
	Numbers          Numberer
	Labels           LabelValidator
	Milestones       MilestoneValidator
}

type MilestoneValidator interface {
	MilestoneExists(*firestore.Transaction, string, string) (bool, error)
}

type LabelValidator interface {
	LabelsExist(*firestore.Transaction, string, []string) (bool, error)
}

var _ issueport.Store = (*Store)(nil)

type document struct {
	AssigneeID    string    `firestore:"assigneeId,omitempty"`
	CloseReason   string    `firestore:"closeReason,omitempty"`
	MilestoneID   string    `firestore:"milestoneId,omitempty"`
	SchemaVersion int64     `firestore:"schemaVersion"`
	ID            string    `firestore:"id"`
	RepositoryID  string    `firestore:"repositoryId"`
	Number        int64     `firestore:"number"`
	Title         string    `firestore:"title"`
	Body          string    `firestore:"body"`
	State         string    `firestore:"state"`
	CreatorID     string    `firestore:"creatorId"`
	Version       int64     `firestore:"version"`
	CreatedAt     time.Time `firestore:"createdAt"`
	UpdatedAt     time.Time `firestore:"updatedAt"`
	LabelIDs      []string  `firestore:"labelIds,omitempty"`
}

func encode(i issueentity.Issue) document {
	return document{i.AssigneeID, i.CloseReason, i.MilestoneID, 1, i.ID, i.RepositoryID, i.Number, i.Title, i.Body, i.State, i.CreatorID, i.Version, i.CreatedAt, i.UpdatedAt, append([]string{}, i.LabelIDs...)}
}

func decode(snap *firestore.DocumentSnapshot, err error, repositoryID string) (issueentity.Issue, error) {
	if status.Code(err) == codes.NotFound {
		return issueentity.Issue{}, issueentity.ErrNotFound
	}
	if err != nil {
		return issueentity.Issue{}, err
	}
	var d document
	if err := snap.DataTo(&d); err != nil {
		return issueentity.Issue{}, err
	}
	c, err := issueentity.Normalize(issueentity.Content{Title: d.Title, Body: d.Body})
	ids, idErr := labeldomain.NormalizeIDs(d.LabelIDs)
	if idErr != nil || (d.MilestoneID != "" && !repositoryentity.ValidID(d.MilestoneID)) {
		return issueentity.Issue{}, issueport.ErrUnavailable
	}
	if err != nil || !d.validForProjectReference(snap.Ref.ID, repositoryID) || !repositoryentity.ValidID(d.ID) || d.Number < 1 || d.Number > repositoryentity.MaxResourceNumber || d.Version < 1 || d.Version > repositoryentity.MaxResourceNumber || d.CreatorID == "" || d.CreatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) || c.Title != d.Title || c.Body != d.Body {
		return issueentity.Issue{}, issueport.ErrUnavailable
	}
	return issueentity.Issue{AssigneeID: d.AssigneeID, CloseReason: d.CloseReason, ID: d.ID, RepositoryID: d.RepositoryID, Number: d.Number, Title: d.Title, Body: d.Body, State: d.State, CreatorID: d.CreatorID, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, LabelIDs: ids, MilestoneID: d.MilestoneID}, nil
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
	for _, known := range []error{issueentity.ErrInput, issueentity.ErrNotFound, issueentity.ErrForbidden, issueentity.ErrConflict, issueentity.ErrCreationConflict, issueport.ErrUnavailable, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			return err
		}
	}
	switch {
	case errors.Is(err, repositoryentity.ErrNotFound):
		return issueentity.ErrNotFound
	case errors.Is(err, repositoryentity.ErrCreationConflict):
		return issueentity.ErrCreationConflict
	default:
		return firestoreutil.NormalizeContextError(err)
	}
}

func (s *Store) Get(ctx context.Context, scope repositorydto.ContentScope, actor, id string) (result issueentity.Issue, err error) {
	defer func() { err = translateStoreError(err) }()
	if !s.ready() {
		return result, issueport.ErrUnavailable
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.requirePermission(tx, scope, actor, auth.ViewRepository); err != nil {
			return err
		}
		snap, err := tx.Get(s.repositoryRef(scope.ID).Collection("issues").Doc(id))
		result, err = decode(snap, err, scope.ID)
		return err
	}, firestore.ReadOnly)
	return result, err
}

type cursor struct {
	Scope  string
	Number int64
}

func (s *Store) List(ctx context.Context, scope repositorydto.ContentScope, actor string, f issuedto.Filter) (result issuedto.Page, err error) {
	defer func() { err = translateStoreError(err) }()
	result.Items = []issueentity.Issue{}
	if !s.ready() {
		return result, issueport.ErrUnavailable
	}
	key, err := json.Marshal([]string{s.ChannelID, scope.ID, actor, f.State, f.Query})
	if err != nil {
		return result, err
	}
	scopeKey := firestorekey.Digest(key)
	var c cursor
	if f.Cursor != "" {
		b, decodeErr := base64.RawURLEncoding.DecodeString(f.Cursor)
		if decodeErr != nil || json.Unmarshal(b, &c) != nil || c.Scope != scopeKey || c.Number < 1 || c.Number > repositoryentity.MaxResourceNumber {
			return result, issueentity.ErrInput
		}
	}
	q := s.repositoryRef(scope.ID).Collection("issues").OrderBy("number", firestore.Desc)
	if c.Number != 0 {
		q = q.StartAfter(c.Number)
	}
	var docs []*firestore.DocumentSnapshot
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.requirePermission(tx, scope, actor, auth.ViewRepository); err != nil {
			return err
		}
		snapshots, err := tx.Documents(q.Limit(21)).GetAll()
		docs = snapshots
		return err
	}, firestore.ReadOnly)
	if err != nil {
		return result, err
	}
	more := len(docs) > 20
	if more {
		docs = docs[:20]
	}
	for _, snap := range docs {
		i, err := decode(snap, nil, scope.ID)
		if err != nil {
			return issuedto.Page{}, err
		}
		c = cursor{Scope: scopeKey, Number: i.Number}
		if (f.State == "" || f.State == i.State) && strings.Contains(strings.ToLower(i.Title), strings.ToLower(f.Query)) {
			result.Items = append(result.Items, i)
		}
	}
	if more {
		b, err := json.Marshal(c)
		if err != nil {
			return issuedto.Page{}, err
		}
		result.NextCursor = base64.RawURLEncoding.EncodeToString(b)
	}
	return result, nil
}

func (s *Store) Create(ctx context.Context, repo repositorydto.ContentScope, actorID, idempotencyKey string, c issueentity.Content) (result issueentity.Issue, err error) {
	defer func() { err = translateStoreError(err) }()
	if !s.ready() || s.Numbers == nil {
		return result, issueport.ErrUnavailable
	}
	// This explicit v1 encoding is persisted as the creation receipt's payload hash.
	payload, err := json.Marshal(struct {
		Version int    `json:"version"`
		Title   string `json:"title"`
		Body    string `json:"body"`
	}{1, c.Title, c.Body})
	if err != nil {
		return result, err
	}
	reference, err := s.Numbers.CreateNumberedResource(ctx, repositoryentity.NumberedCreation{RepositoryID: repo.ID, OwnerID: repo.OwnerID, ActorID: actorID, ResourceType: "issue", IdempotencyKey: idempotencyKey, PayloadHash: firestorekey.Digest(payload)}, func(_ context.Context, tx *firestore.Transaction, ref repositoryentity.NumberedResource) error {
		i := issueentity.Issue{ID: ref.ResourceID, RepositoryID: repo.ID, Number: ref.Number, Title: c.Title, Body: c.Body, State: "open", CreatorID: actorID, Version: 1, CreatedAt: ref.CreatedAt, UpdatedAt: ref.CreatedAt}
		return tx.Create(s.repositoryRef(repo.ID).Collection("issues").Doc(i.ID), encode(i))
	})
	if err != nil {
		return result, err
	}
	// Replays return the same identity/number and its current persisted snapshot.
	return s.Get(ctx, repo, actorID, reference.ResourceID)
}

type change struct {
	PriorReason string    `firestore:"priorCloseReason,omitempty"`
	CloseReason string    `firestore:"closeReason,omitempty"`
	ActorID     string    `firestore:"actorId"`
	From        string    `firestore:"fromState"`
	To          string    `firestore:"toState"`
	Version     int64     `firestore:"version"`
	At          time.Time `firestore:"at"`
}

func (s *Store) RunUpdate(ctx context.Context, scope repositorydto.ContentScope, id string, update func(issueport.UpdateWork) (issueentity.Issue, error)) (result issueentity.Issue, err error) {
	defer func() { err = translateStoreError(err) }()
	if !s.ready() {
		return result, issueport.ErrUnavailable
	}
	parent := s.repositoryRef(scope.ID)
	ref := parent.Collection("issues").Doc(id)
	err = s.Client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		var err error
		result, err = update(updateWork{tx: tx, store: s, scope: scope, parent: parent, ref: ref})
		return err
	})
	if err != nil {
		return issueentity.Issue{}, err
	}
	return result, nil
}

type updateWork struct {
	tx          *firestore.Transaction
	store       *Store
	scope       repositorydto.ContentScope
	parent, ref *firestore.DocumentRef
}

func (w updateWork) CheckPermission(actor string, permission auth.RepositoryPermission) error {
	return w.store.requirePermission(w.tx, w.scope, actor, permission)
}

func (s *Store) requirePermission(tx *firestore.Transaction, scope repositorydto.ContentScope, actor string, permission auth.RepositoryPermission) error {
	if s.AllowsRepository == nil {
		return issueport.ErrUnavailable
	}
	allowed, err := s.AllowsRepository(tx, scope.ID, scope.OwnerID, actor, permission)
	if err != nil {
		return err
	}
	if !allowed {
		return issueentity.ErrNotFound
	}
	return nil
}

func (w updateWork) Current() (issueentity.Issue, error) {
	snap, err := w.tx.Get(w.ref)
	return decode(snap, err, w.scope.ID)
}

func (w updateWork) ValidateLabels(ids []string) error {
	if w.store.Labels == nil {
		return issueport.ErrUnavailable
	}
	exists, err := w.store.Labels.LabelsExist(w.tx, w.scope.ID, ids)
	if err == nil && !exists {
		return issueentity.ErrInput
	}
	return err
}

func (w updateWork) ValidateMilestone(id string) error {
	if w.store.Milestones == nil {
		return issueport.ErrUnavailable
	}
	exists, err := w.store.Milestones.MilestoneExists(w.tx, w.scope.ID, id)
	if err == nil && !exists {
		return issueentity.ErrInput
	}
	return err
}

func (w updateWork) Save(actor string, previous, updated issueentity.Issue) error {
	if err := w.tx.Set(w.ref, encode(updated)); err != nil {
		return err
	}
	return w.tx.Create(w.ref.Collection("changes").Doc(strconv.FormatInt(updated.Version, 10)), change{previous.CloseReason, updated.CloseReason, actor, previous.State, updated.State, updated.Version, updated.UpdatedAt})
}

func CountRepositoryIssues(documents func(firestore.Query) *firestore.DocumentIterator, repository *firestore.DocumentRef, milestoneID string) (issuedto.StateCounts, error) {
	q := repository.Collection("issues").Select("id", "schemaVersion", "repositoryId", "state")
	if milestoneID != "" {
		q = q.Where("milestoneId", "==", milestoneID)
	}
	rows, err := documents(q).GetAll()
	if err != nil {
		return issuedto.StateCounts{}, err
	}
	var counts issuedto.StateCounts
	for _, row := range rows {
		var doc document
		if err := row.DataTo(&doc); err != nil {
			return issuedto.StateCounts{}, err
		}
		if doc.SchemaVersion != 1 || doc.ID != row.Ref.ID || doc.RepositoryID != repository.ID {
			return issuedto.StateCounts{}, issueport.ErrUnavailable
		}
		switch doc.State {
		case "open":
			counts.Open++
		case "in_progress":
			counts.InProgress++
		case "completed":
			counts.Completed++
		default:
			return issuedto.StateCounts{}, issueport.ErrUnavailable
		}
	}
	return counts, nil
}

func (d document) validForProjectReference(id, rid string) bool {
	return d.SchemaVersion == 1 && d.ID == id && d.RepositoryID == rid && d.Title != "" && issuepolicy.ValidState(d.State)
}

// ProjectReference reads Issue-owned fields in the caller's transaction.
func ProjectReference(tx *firestore.Transaction, channel *firestore.DocumentRef, repositoryID, id string) (title, state string, err error) {
	snap, err := tx.Get(channel.Collection("repositories").Doc(repositoryID).Collection("issues").Doc(id))
	if err != nil {
		return "", "", err
	}
	var d document
	if err := snap.DataTo(&d); err != nil {
		return "", "", err
	}
	if !d.validForProjectReference(id, repositoryID) {
		return "", "", issueport.ErrUnavailable
	}
	return d.Title, d.State, nil
}

// RepositoryIssueCounts supplies the repository statistics projection within its read transaction.
func RepositoryIssueCounts(tx *firestore.Transaction, repository *firestore.DocumentRef) (repostats.IssueCounts, error) {
	counts, err := CountRepositoryIssues(func(q firestore.Query) *firestore.DocumentIterator { return tx.Documents(q) }, repository, "")
	return repostats.IssueCounts{Open: counts.Open, InProgress: counts.InProgress, Completed: counts.Completed}, err
}
