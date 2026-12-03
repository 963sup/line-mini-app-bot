package firestore

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	"github.com/963sup/line-mini-app-bot/internal/business/label"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	"github.com/963sup/line-mini-app-bot/internal/platform/writeoutcome"
)

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/firestore"

	issueport "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/application/port"
	issueentity "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/domain/entity"
	issuepolicy "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/domain/policy"

	firestoreutil "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Numberer interface {
	CreateNumberedResource(context.Context, repository.NumberedCreation, func(context.Context, *firestore.Transaction, repository.NumberedResource) error) (repository.NumberedResource, error)
}
type Store struct {
	OrganizationMember func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	Byline             func(*firestore.Transaction, string, string) (*identity.Attribution, error)
	AllowsRepository   func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	Client             *firestore.Client
	ChannelID          string
	Numbers            Numberer
	Labels             LabelValidator
	Milestones         MilestoneValidator
}

type MilestoneValidator interface {
	MilestoneExists(*firestore.Transaction, string, string) (bool, error)
}

type LabelValidator interface {
	LabelsExist(*firestore.Transaction, string, []string) (bool, error)
}

var _ issueport.Store = (*Store)(nil)

type document struct {
	AssigneeIDs   []string  `firestore:"assigneeIds"`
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

func encode(i issue.Issue) document {
	return document{append([]string{}, i.AssigneeIDs...), i.CloseReason, i.MilestoneID, 1, i.ID, i.RepositoryID, i.Number, i.Title, i.Body, i.State, i.CreatorID, i.Version, i.CreatedAt, i.UpdatedAt, append([]string{}, i.LabelIDs...)}
}

func validStoredAssignees(snap *firestore.DocumentSnapshot, field string, ids []string) bool {
	value, err := snap.DataAt(field)
	if err != nil || value == nil {
		return false
	}
	sorted, err := issueentity.NormalizeAssignees(ids)
	return err == nil && slices.Equal(ids, sorted)
}

func decode(snap *firestore.DocumentSnapshot, err error, repositoryID string) (issue.Issue, error) {
	if status.Code(err) == codes.NotFound {
		return issue.Issue{}, issue.ErrNotFound
	}
	if err != nil {
		return issue.Issue{}, err
	}
	var d document
	if err := snap.DataTo(&d); err != nil {
		return issue.Issue{}, err
	}
	c, err := issueentity.Normalize(issue.Content{Title: d.Title, Body: d.Body})
	ids, idErr := label.NormalizeIDs(d.LabelIDs)
	// Refuse a mixed schema before an update can replace the document.
	_, scalarErr := snap.DataAt("assigneeId")
	var missing *firestore.FieldNotFoundError
	if !errors.As(scalarErr, &missing) || !validStoredAssignees(snap, "assigneeIds", d.AssigneeIDs) {
		return issue.Issue{}, issueport.ErrUnavailable
	}
	if idErr != nil || (d.MilestoneID != "" && !repository.ValidResourceID(d.MilestoneID)) {
		return issue.Issue{}, issueport.ErrUnavailable
	}
	if err != nil || !d.validForProjectReference(snap.Ref.ID, repositoryID) || !repository.ValidResourceID(d.ID) || d.Number < 1 || d.Number > repository.MaxResourceNumber || d.Version < 1 || d.Version > repository.MaxResourceNumber || d.CreatorID == "" || d.CreatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) || c.Title != d.Title || c.Body != d.Body {
		return issue.Issue{}, issueport.ErrUnavailable
	}
	return issue.Issue{AssigneeIDs: append([]string{}, d.AssigneeIDs...), CloseReason: d.CloseReason, ID: d.ID, RepositoryID: d.RepositoryID, Number: d.Number, Title: d.Title, Body: d.Body, State: d.State, CreatorID: d.CreatorID, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, LabelIDs: ids, MilestoneID: d.MilestoneID}, nil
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
	for _, known := range []error{issue.ErrInput, issue.ErrNotFound, issue.ErrForbidden, issue.ErrConflict, issue.ErrCreationConflict, issueport.ErrUnavailable, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			return err
		}
	}
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return issue.ErrNotFound
	case errors.Is(err, repository.ErrCreationConflict):
		return issue.ErrCreationConflict
	default:
		return firestoreutil.NormalizeContextError(err)
	}
}

func (s *Store) projectAssignees(ctx context.Context, tx *firestore.Transaction, scope repository.ContentScope, item *issue.Issue, canTriage bool) error {
	item.CanViewAssignee = canTriage && scope.CanTriage
	if !item.CanViewAssignee {
		item.AssigneeIDs = nil
		return nil
	}
	visible := make([]string, 0, len(item.AssigneeIDs))
	for _, target := range item.AssigneeIDs {
		allowed, err := s.AllowsRepository(tx, scope.ID, scope.OwnerID, target, auth.ViewRepository)
		if err != nil {
			return err
		}
		if allowed {
			visible = append(visible, target)
			repository.RecordRepositoryReader(ctx, target)
		}
	}
	item.AssigneeIDs = visible
	return nil
}

func (s *Store) Get(ctx context.Context, scope repository.ContentScope, actor, id string) (result issue.Issue, err error) {
	defer func() { err = translateStoreError(err) }()
	if !s.ready() {
		return result, issueport.ErrUnavailable
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if err := s.requirePermission(tx, scope, actor, auth.ViewRepositoryCollaboration); err != nil {
			return err
		}
		snap, err := tx.Get(s.repositoryRef(scope.ID).Collection("issues").Doc(id))
		result, err = decode(snap, err, scope.ID)
		if err != nil {
			return err
		}
		result.CanViewAssignee, err = s.AllowsRepository(tx, scope.ID, scope.OwnerID, actor, auth.TriageIssues)
		if err != nil {
			return err
		}
		if err := s.projectAssignees(ctx, tx, scope, &result, result.CanViewAssignee); err != nil {
			return err
		}
		result.AudienceOnly = !scope.CanReadProtected
		if s.Byline != nil {
			result.Author, err = s.Byline(tx, actor, result.CreatorID)
			if err != nil {
				return err
			}
			repository.RecordByline(ctx, result.CreatorID, result.Author)
		}
		return nil
	}, firestore.ReadOnly)
	return result, err
}

type cursor struct {
	Scope  string
	Number int64
}

func (s *Store) List(ctx context.Context, scope repository.ContentScope, actor string, f issue.Filter) (result issue.Page, err error) {
	defer func() { err = translateStoreError(err) }()
	result.Items = []issue.Issue{}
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
		if decodeErr != nil || json.Unmarshal(b, &c) != nil || c.Scope != scopeKey || c.Number < 1 || c.Number > repository.MaxResourceNumber {
			return result, issue.ErrInput
		}
	}
	q := s.repositoryRef(scope.ID).Collection("issues").OrderBy("number", firestore.Desc)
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
		canTriage, err := s.AllowsRepository(tx, scope.ID, scope.OwnerID, actor, auth.TriageIssues)
		if err != nil {
			return err
		}
		result = issue.Page{Items: []issue.Issue{}}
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
			if (f.State == "" || f.State == i.State) && strings.Contains(strings.ToLower(i.Title), strings.ToLower(f.Query)) {
				i.AudienceOnly = !scope.CanReadProtected
				if s.Byline != nil {
					i.Author, err = s.Byline(tx, actor, i.CreatorID)
					if err != nil {
						return err
					}
					repository.RecordByline(ctx, i.CreatorID, i.Author)
				}
				if err := s.projectAssignees(ctx, tx, scope, &i, canTriage); err != nil {
					return err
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

func (s *Store) Create(ctx context.Context, repo repository.ContentScope, actorID, idempotencyKey string, c issue.Content) (result issue.Issue, err error) {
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
	reference, err := s.Numbers.CreateNumberedResource(ctx, repository.NumberedCreation{RepositoryID: repo.ID, OwnerID: repo.OwnerID, ActorID: actorID, ResourceType: "issue", IdempotencyKey: idempotencyKey, PayloadHash: firestorekey.Digest(payload)}, func(_ context.Context, tx *firestore.Transaction, ref repository.NumberedResource) error {
		i := issue.Issue{ID: ref.ResourceID, RepositoryID: repo.ID, Number: ref.Number, Title: c.Title, Body: c.Body, State: "open", CreatorID: actorID, Version: 1, CreatedAt: ref.CreatedAt, UpdatedAt: ref.CreatedAt}
		doc := s.repositoryRef(repo.ID).Collection("issues").Doc(i.ID)
		if err := tx.Create(doc, encode(i)); err != nil {
			return err
		}
		return tx.Create(doc.Collection("changes").Doc("1"), change{PriorAssigneeIDs: []string{}, AssigneeIDs: []string{}, To: i.State, Version: 1, ActorID: actorID, At: i.CreatedAt})
	})
	if err != nil {
		return result, err
	}
	// Replays return the same identity/number and its current persisted snapshot.
	return writeoutcome.AfterCommit(s.Get(ctx, repo, actorID, reference.ResourceID))
}

type change struct {
	PriorAssigneeIDs []string  `firestore:"priorAssigneeIds"`
	AssigneeIDs      []string  `firestore:"assigneeIds"`
	PriorReason      string    `firestore:"priorCloseReason,omitempty"`
	CloseReason      string    `firestore:"closeReason,omitempty"`
	ActorID          string    `firestore:"actorId"`
	From             string    `firestore:"fromState"`
	To               string    `firestore:"toState"`
	Version          int64     `firestore:"version"`
	At               time.Time `firestore:"at"`
}

func (s *Store) RunUpdate(ctx context.Context, scope repository.ContentScope, actor, id string, update func(issueport.UpdateWork) (issue.Issue, error)) (result issue.Issue, err error) {
	defer func() { err = translateStoreError(err) }()
	if !s.ready() {
		return result, issueport.ErrUnavailable
	}
	parent := s.repositoryRef(scope.ID)
	ref := parent.Collection("issues").Doc(id)
	err = s.Client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		var err error
		_, err = update(updateWork{tx: tx, store: s, scope: scope, parent: parent, ref: ref})
		return err
	})
	if err != nil {
		return issue.Issue{}, err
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

func (s *Store) requirePermission(tx *firestore.Transaction, scope repository.ContentScope, actor string, permission auth.RepositoryPermission) error {
	if s.AllowsRepository == nil {
		return issueport.ErrUnavailable
	}
	allowed, err := s.AllowsRepository(tx, scope.ID, scope.OwnerID, actor, permission)
	if err != nil {
		return err
	}
	if !allowed {
		return issue.ErrNotFound
	}
	return nil
}

func (w updateWork) CheckAssignee(actor, target string) error {
	if err := w.CheckPermission(target, auth.ViewRepository); err != nil {
		return err
	}
	if actor == target {
		return nil
	}
	allowed, err := w.store.AllowsRepository(w.tx, w.scope.ID, w.scope.OwnerID, target, auth.WriteRepositoryContent)
	if err != nil || allowed {
		return err
	}
	if w.scope.OrganizationOwned {
		if w.store.OrganizationMember == nil {
			return issueport.ErrUnavailable
		}
		member, err := w.store.OrganizationMember(w.tx, w.parent.Parent.Parent, w.scope.OwnerID, target)
		if err != nil || member {
			return err
		}
	}
	commenter, err := w.store.hasIssueComment(w.tx, w.ref, target)
	if err != nil || commenter {
		return err
	}
	return issue.ErrNotFound
}

func (w updateWork) Current() (issue.Issue, error) {
	snap, err := w.tx.Get(w.ref)
	return decode(snap, err, w.scope.ID)
}

func (w updateWork) ValidateLabels(ids []string) error {
	if w.store.Labels == nil {
		return issueport.ErrUnavailable
	}
	exists, err := w.store.Labels.LabelsExist(w.tx, w.scope.ID, ids)
	if err == nil && !exists {
		return issue.ErrInput
	}
	return err
}

func (w updateWork) ValidateMilestone(id string) error {
	if w.store.Milestones == nil {
		return issueport.ErrUnavailable
	}
	exists, err := w.store.Milestones.MilestoneExists(w.tx, w.scope.ID, id)
	if err == nil && !exists {
		return issue.ErrInput
	}
	return err
}

func (w updateWork) Save(actor string, previous, updated issue.Issue) error {
	if err := w.tx.Set(w.ref, encode(updated)); err != nil {
		return err
	}
	return w.tx.Create(w.ref.Collection("changes").Doc(strconv.FormatInt(updated.Version, 10)), change{PriorAssigneeIDs: previous.AssigneeIDs, AssigneeIDs: updated.AssigneeIDs, PriorReason: previous.CloseReason, CloseReason: updated.CloseReason, ActorID: actor, From: previous.State, To: updated.State, Version: updated.Version, At: updated.UpdatedAt})
}

// MilestoneIssueCounts reads canonical issue state for a milestone in the caller's transaction.
func MilestoneIssueCounts(tx *firestore.Transaction, parent *firestore.DocumentRef, milestoneID string) (repository.IssueCounts, error) {
	q := parent.Collection("issues").Select("id", "schemaVersion", "repositoryId", "state")
	if milestoneID != "" {
		q = q.Where("milestoneId", "==", milestoneID)
	}
	rows, err := tx.Documents(q).GetAll()
	if err != nil {
		return repository.IssueCounts{}, err
	}
	var counts repository.IssueCounts
	for _, row := range rows {
		var doc document
		if err := row.DataTo(&doc); err != nil {
			return repository.IssueCounts{}, err
		}
		if doc.SchemaVersion != 1 || doc.ID != row.Ref.ID || doc.RepositoryID != parent.ID {
			return repository.IssueCounts{}, issueport.ErrUnavailable
		}
		switch doc.State {
		case "open":
			counts.Open++
		case "in_progress":
			counts.InProgress++
		case "completed":
			counts.Completed++
		default:
			return repository.IssueCounts{}, issueport.ErrUnavailable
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
func RepositoryIssueCounts(tx *firestore.Transaction, parent *firestore.DocumentRef) (repository.IssueCounts, error) {
	return MilestoneIssueCounts(tx, parent, "")
}
