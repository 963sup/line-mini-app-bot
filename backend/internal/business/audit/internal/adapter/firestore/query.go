// Package auditdb reads committed governance receipts in an authorized transaction.
package auditdb

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/audit"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/api/iterator"
)

type AuthorizeOwner func(*firestore.Transaction, *firestore.DocumentRef, audit.Scope, string) (bool, error)

// OwnerReaders supplies authority facts in the audit transaction.
type OwnerReaders struct {
	OrganizationOwners func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, error)
	ActiveAccount      func(*firestore.Transaction, string) (bool, error)
	EnterpriseRole     func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
}

func (r OwnerReaders) Allows(tx *firestore.Transaction, root *firestore.DocumentRef, scope audit.Scope, actor string) (bool, error) {
	if scope.Kind == "organization" {
		owners, err := r.OrganizationOwners(tx, root, scope.ID)
		return slices.Contains(owners, actor), err
	}
	ok, err := r.ActiveAccount(tx, actor)
	if err != nil || !ok {
		return false, err
	}
	role, err := r.EnterpriseRole(tx, root, scope.ID, actor)
	return role == "owner", err
}

type Store struct {
	DB           *firestore.Client
	Channel      string
	Authorize    AuthorizeOwner
	Affiliations func(*firestore.Transaction, *firestore.DocumentRef, string) (map[string]time.Time, error)
	Repositories func(*firestore.Transaction, *firestore.DocumentRef, string) ([]*firestore.DocumentRef, error)
}

// List checks current ownership in the same transaction as the receipt reads.
// Only receipts with unambiguous original scope can appear.
func (s Store) List(ctx context.Context, actor string, scope audit.Scope, filter audit.Filter, after *audit.Position) (*audit.Page, error) {
	if actor == "" || scope.ID == "" || strings.Contains(scope.ID, "/") || (scope.Kind != "organization" && scope.Kind != "enterprise") || s.Authorize == nil {
		return nil, audit.ErrNotFound
	}
	if s.DB == nil || s.Channel == "" {
		return nil, errors.New("audit store unavailable")
	}
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, audit.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*audit.Page, error) {
		if err := s.checkOwner(tx, root, scope, actor); err != nil {
			return nil, err
		}
		return s.projectPage(tx, root, scope, filter, after, time.Now().UTC())
	})
}

func (s Store) checkOwner(tx *firestore.Transaction, root *firestore.DocumentRef, scope audit.Scope, actor string) error {
	allowed, err := s.Authorize(tx, root, scope, actor)
	if err != nil {
		return err
	}
	if !allowed {
		return audit.ErrNotFound
	}
	return nil
}

func (s Store) projectPage(tx *firestore.Transaction, root *firestore.DocumentRef, scope audit.Scope, filter audit.Filter, after *audit.Position, now time.Time) (*audit.Page, error) {
	if _, err := audit.ProjectPage(now, filter, after, nil); err != nil {
		return nil, err
	}
	scopes := map[audit.Scope]time.Time{scope: {}}
	if scope.Kind == "enterprise" && s.Affiliations != nil {
		links, err := s.Affiliations(tx, root, scope.ID)
		if err != nil {
			return nil, err
		}
		for id, start := range links {
			if !start.IsZero() {
				scopes[audit.Scope{Kind: "organization", ID: id}] = start
			}
		}
	}
	var candidates []audit.Event
	for origin, attached := range scopes {
		queries, err := s.sources(tx, root, origin)
		if err != nil {
			return nil, err
		}
		for _, q := range queries {
			rows, err := readReceipts(tx, q, origin, attached, now, filter, after)
			if err != nil {
				return nil, err
			}
			candidates = append(candidates, rows...)
		}
	}
	page, err := audit.ProjectPage(now, filter, after, candidates)
	return &page, err
}

type receiptSource struct {
	query      firestore.Query
	timestamp  string
	repository string
	collection string
}

func (s Store) sources(tx *firestore.Transaction, root *firestore.DocumentRef, scope audit.Scope) ([]receiptSource, error) {
	membership := root.Collection("membershipAudits").Where("resourceType", "==", scope.Kind).Where("resourceId", "==", scope.ID)
	resource := root.Collection(scope.Kind + "s").Doc(scope.ID)
	result := []receiptSource{{query: membership, timestamp: "at"}, {query: resource.Collection("governanceDenials").Query, timestamp: "at", collection: "governanceDenials"}}
	if scope.Kind != "organization" {
		return result, nil
	}
	org := root.Collection("organizations").Doc(scope.ID)
	for _, name := range []string{"ownerChanges", "basePermissionChanges", "enterpriseLinkChanges"} {
		result = append(result, receiptSource{query: org.Collection(name).Query, timestamp: "at"})
	}
	// An organization's log includes only repositories it currently owns. Each
	// source receipt must independently attest ownership at the time of change.
	if s.Repositories == nil {
		return result, nil
	}
	repos, err := s.Repositories(tx, root, scope.ID)
	if err != nil {
		return nil, err
	}
	for _, repo := range repos {
		for _, c := range []struct{ name, at string }{{"changes", "at"}, {"teamGrantChanges", "committedAt"}, {"collaborationAudits", "committedAt"}} {
			result = append(result, receiptSource{query: repo.Collection(c.name).Query, timestamp: c.at, repository: repo.ID, collection: c.name})
		}
	}
	return result, nil
}

func (s receiptSource) event(d *firestore.DocumentSnapshot, scope audit.Scope) (audit.Event, error) {
	var record struct {
		Action               string    `firestore:"action"`
		Actor                string    `firestore:"actorUserId"`
		RequestID            string    `firestore:"requestId"`
		Revision             int64     `firestore:"revision"`
		Version              int64     `firestore:"version"`
		At                   time.Time `firestore:"at"`
		PreviousRole         string    `firestore:"previousRole"`
		Role                 string    `firestore:"role"`
		PreviousEnterpriseID string    `firestore:"previousEnterpriseId"`
		EnterpriseID         string    `firestore:"enterpriseId"`
		PreviousStatus       string    `firestore:"previousStatus"`
		Status               string    `firestore:"status"`
		PreviousVisibility   string    `firestore:"previousVisibility"`
		Visibility           string    `firestore:"visibility"`
		RepositoryID         string    `firestore:"repositoryId"`
		OwnerType            string    `firestore:"ownerType"`
		OwnerID              string    `firestore:"ownerId"`
		OrganizationID       string    `firestore:"organizationId"`
		CommittedAt          time.Time `firestore:"committedAt"`
		ScopeType            string    `firestore:"scopeType"`
		ScopeID              string    `firestore:"scopeId"`
		ActorID              string    `firestore:"actorId"`
		BeforeRole           string    `firestore:"beforeRole"`
		Change               struct {
			Action    string `firestore:"action"`
			RequestID string `firestore:"requestId"`
			Role      string `firestore:"role"`
		} `firestore:"change"`
	}
	if err := d.DataTo(&record); err != nil {
		return audit.Event{}, err
	}
	result := audit.Event{ID: firestorekey.Encode(d.Ref.Path), ScopeType: scope.Kind, ScopeID: scope.ID, Resource: scope.ID, Result: "success",
		Actor: record.Actor, Action: record.Action, RequestID: record.RequestID, Revision: record.Revision, At: record.At,
		PreviousRole: record.PreviousRole, Role: record.Role, PreviousEnterpriseID: record.PreviousEnterpriseID,
		EnterpriseID: record.EnterpriseID, PreviousVisibility: record.PreviousVisibility, Visibility: record.Visibility}
	if result.Revision == 0 {
		result.Revision = record.Version
	}
	if s.collection == "governanceDenials" {
		return audit.Event{ID: result.ID, At: record.At, Actor: record.Actor, Action: record.Action, Resource: scope.ID, ScopeType: scope.Kind, ScopeID: scope.ID, RequestID: record.RequestID, Result: "denied"}, nil
	}
	if s.repository == "" {
		return result, nil
	}
	if record.RepositoryID != s.repository {
		return audit.Event{}, nil
	}
	result.Resource = s.repository
	switch s.collection {
	case "changes":
		if record.OwnerType != "ORGANIZATION" || record.OwnerID != scope.ID {
			return audit.Event{}, nil
		}
		switch record.Action {
		case "visibility_changed":
		case "deleted", "restored", "archived", "unarchived":
			result.PreviousStatus, result.Status = record.PreviousStatus, record.Status
		default:
			return audit.Event{}, nil
		}
	case "teamGrantChanges":
		if record.OrganizationID != scope.ID {
			return audit.Event{}, nil
		}
		result.Action = "team_grant_changed"
		result.At = record.CommittedAt
		result.RequestID = d.Ref.ID
	case "collaborationAudits":
		if record.ScopeType != "organization" || record.ScopeID != scope.ID {
			return audit.Event{}, nil
		}
		result.Action = record.Change.Action
		result.Actor = record.ActorID
		result.PreviousRole = record.BeforeRole
		result.Role = record.Change.Role
		result.RequestID = record.Change.RequestID
		result.At = record.CommittedAt
	}
	return result, nil
}

func readReceipts(tx *firestore.Transaction, source receiptSource, scope audit.Scope, attached, now time.Time, filter audit.Filter, after *audit.Position) ([]audit.Event, error) {
	at := source.timestamp
	q := source.query.Where(at, ">", now.Add(-audit.OnlineWindow)).Where(at, "<=", now)
	if !filter.From.IsZero() {
		q = q.Where(at, ">=", filter.From)
	}
	if !filter.Until.IsZero() {
		q = q.Where(at, "<", filter.Until)
	}
	if after != nil {
		q = q.Where(at, "<=", after.At)
	}
	it := tx.Documents(q.OrderBy(at, firestore.Desc))
	defer it.Stop()
	var rows []audit.Event
	var stopAfter time.Time
	for {
		d, err := it.Next()
		if err == iterator.Done {
			return rows, nil
		}
		if err != nil {
			return nil, err
		}
		if d.CreateTime.Before(attached) {
			continue
		}
		record, err := source.event(d, scope)
		if err != nil {
			return nil, err
		}
		if record.Action == "" || record.Actor == "" {
			continue
		}
		if !stopAfter.IsZero() && record.At.Before(stopAfter) {
			return rows, nil
		}
		if (filter.Action != "" && record.Action != filter.Action) || (filter.RequestID != "" && record.RequestID != filter.RequestID) {
			continue
		}
		id := record.ID
		if after != nil && record.At.Equal(after.At) && id >= after.ID {
			continue
		}
		rows = append(rows, record)
		if len(rows) == filter.Limit+1 {
			stopAfter = record.At
		}
	}
}

// ListPage binds the storage position to the full authorized query.
func (s Store) ListPage(ctx context.Context, actor string, scope audit.Scope, filter audit.Filter, cursor *string) ([]audit.Event, string, error) {
	key := []any{s.Channel, actor, scope, filter}
	var after *audit.Position
	if cursor != nil {
		if len(*cursor) > 1024 {
			return nil, "", audit.ErrQuery
		}
		last, ok := firestorekey.DecodeCursor(*cursor, key)
		if !ok || json.Unmarshal([]byte(last), &after) != nil || after == nil || len(after.ID) != 64 {
			return nil, "", audit.ErrQuery
		}
	}
	page, err := s.List(ctx, actor, scope, filter, after)
	if err != nil {
		return nil, "", err
	}
	if page.Next == nil {
		return page.Events, "", nil
	}
	b, err := json.Marshal(page.Next)
	if err != nil {
		return nil, "", err
	}
	return page.Events, firestorekey.EncodeCursor(key, string(b)), nil
}
