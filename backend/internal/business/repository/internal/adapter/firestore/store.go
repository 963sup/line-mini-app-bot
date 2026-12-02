package firestore

import (
	authroles "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto"
	repositoryport "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/port"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"

	"cloud.google.com/go/firestore"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Store struct {
	ConsumeBinding func(*firestore.Transaction, *firestore.DocumentRef, authroles.Binding, time.Time, string) error

	OwnedOrganizations    func(context.Context, string) ([]string, error)
	FormalOwners          func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, error)
	ActiveAccount         func(*firestore.Transaction, string) (bool, error)
	OrganizationVisible   func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	CheckResourceLocation func(*firestore.Transaction, *firestore.DocumentRef, repository.NumberedResource) error
	CountIssues           func(*firestore.Transaction, *firestore.DocumentRef) (repository.IssueCounts, error)
	CountDiscussions      func(*firestore.Transaction, *firestore.DocumentRef) (int64, error)
	CountMilestones       func(*firestore.Transaction, *firestore.DocumentRef) (int64, error)
	CountProjects         func(*firestore.Transaction, string, string, string) (int64, error)
	Client                *firestore.Client
	ChannelID             string
}

type document struct {
	Discoverable bool             `firestore:"discoverable,omitempty"`
	ID           string           `firestore:"id"`
	OwnerType    string           `firestore:"ownerType"`
	OwnerID      string           `firestore:"ownerId"`
	Name         string           `firestore:"name"`
	Slug         string           `firestore:"slug"`
	Status       string           `firestore:"status"`
	Version      int64            `firestore:"version"`
	CreatedAt    time.Time        `firestore:"createdAt"`
	UpdatedAt    time.Time        `firestore:"updatedAt"`
	EventAt      time.Time        `firestore:"eventAt"`
	EventID      string           `firestore:"eventId"`
	Address      *addressDocument `firestore:"address,omitempty"`
}

type addressDocument struct {
	CountryCode string `firestore:"countryCode"`
	PostalCode  string `firestore:"postalCode"`
	AddressLine string `firestore:"addressLine"`
}

func (d document) model() repositoryentity.Repository {
	model := repositoryentity.Repository{ID: d.ID, OwnerType: repositoryentity.OwnerType(d.OwnerType), OwnerID: d.OwnerID, Name: d.Name, Slug: d.Slug, Status: d.Status, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}
	if d.Address != nil {
		model.Address = &repositoryentity.Address{CountryCode: d.Address.CountryCode, PostalCode: d.Address.PostalCode, AddressLine: d.Address.AddressLine}
	}
	return model
}

func (s *Store) ready() bool { return s != nil && s.Client != nil && s.ChannelID != "" }

func (s *Store) channel() *firestore.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID)
}

func (s *Store) repositoryRef(id string) *firestore.DocumentRef {
	return s.channel().Collection("repositories").Doc(id)
}

type lineBindingDocument struct {
	GroupID      string    `firestore:"groupId"`
	RepositoryID string    `firestore:"repositoryId"`
	Status       string    `firestore:"status"`
	EventAt      time.Time `firestore:"eventAt"`
	EventID      string    `firestore:"eventId"`
}

func (s *Store) lineBindingRef(group string) *firestore.DocumentRef {
	return s.channel().Collection("repositoryLineBindings").Doc(firestorekey.Digest([]byte(group)))
}

// ObserveGroup records connectivity even when the chat has no business binding.
func (s *Store) ObserveGroup(ctx context.Context, o repositoryentity.GroupObservation) error {
	if o.At.IsZero() || o.EventID == "" || !lineid.ValidGroup(o.GroupID) || (o.Status != "ACTIVE" && o.Status != "INACTIVE") {
		return repositoryentity.ErrUnavailable
	}
	ref := s.lineBindingRef(o.GroupID)
	o.At = o.At.Truncate(time.Microsecond)
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		var current lineBindingDocument
		snap, err := tx.Get(ref)
		if err == nil {
			if err := snap.DataTo(&current); err != nil {
				return err
			}
			if current.GroupID != o.GroupID || current.RepositoryID != "" && !repositoryentity.ValidID(current.RepositoryID) {
				return repositoryentity.ErrUnavailable
			}
			if o.At.Before(current.EventAt) || o.At.Equal(current.EventAt) && (o.EventID == current.EventID || current.Status == "INACTIVE") {
				return nil
			}
		} else if status.Code(err) != codes.NotFound {
			return err
		}
		if err := tx.Set(ref, map[string]any{"groupId": o.GroupID, "status": o.Status, "eventAt": o.At, "eventId": o.EventID}, firestore.MergeAll); err != nil {
			return err
		}
		if current.RepositoryID == "" || o.Status != "ACTIVE" {
			return nil
		}
		seen := map[string]bool{}
		for _, user := range o.Users {
			if !identity.ValidUserID(user) || seen[user] {
				continue
			}
			seen[user] = true
			candidate := s.channel().Collection("repositoryUsers").Doc(firestorekey.Digest([]byte(user))).Collection("repositories").Doc(current.RepositoryID)
			if err := tx.Set(candidate, map[string]any{"repositoryId": current.RepositoryID}); err != nil {
				return err
			}
		}
		return nil
	})
}

func decode(snap *firestore.DocumentSnapshot, err error) (repositoryentity.Repository, error) {
	if status.Code(err) == codes.NotFound {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	if err != nil {
		return repositoryentity.Repository{}, err
	}
	var d document
	if err := snap.DataTo(&d); err != nil {
		return repositoryentity.Repository{}, err
	}
	model := d.model()
	if !repositoryentity.ValidID(d.ID) || d.ID != snap.Ref.ID || !repositoryentity.ValidTypedOwner(model.OwnerType, d.OwnerID) || d.Version < 1 || !repositoryentity.ValidSlug(d.Slug) || model.Address != nil && !model.Address.Valid() {
		return repositoryentity.Repository{}, repositoryentity.ErrUnavailable
	}
	return model, nil
}

func (s *Store) GetByID(ctx context.Context, id string) (repositoryentity.Repository, error) {
	if !repositoryentity.ValidID(id) {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	return decode(s.repositoryRef(id).Get(ctx))
}

// GetVisible reads repository data and its effective role from one snapshot.
func (s *Store) GetVisible(ctx context.Context, actor, id string) (repositoryentity.Repository, error) {
	return s.visible(ctx, actor, id, false)
}

func (s *Store) visible(ctx context.Context, actor, id string, includeGroup bool) (result repositoryentity.Repository, err error) {
	if !repositoryentity.ValidID(id) || !identity.ValidUserID(actor) {
		return result, repositoryentity.ErrNotFound
	}
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, err := decode(tx.Get(s.repositoryRef(id)))
		if err != nil {
			return err
		}
		result, err = s.authorizeVisible(tx, current, actor, includeGroup)
		return err
	}, firestore.ReadOnly)
	return result, err
}

func (s *Store) authorizeVisible(tx *firestore.Transaction, current repositoryentity.Repository, actor string, includeGroup bool) (repositoryentity.Repository, error) {
	if current.Status != "ACTIVE" {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	_, role, err := s.repositoryRole(tx, current, actor)
	if err != nil {
		return repositoryentity.Repository{}, err
	}
	if !role.Allows(authroles.ViewRepository) {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	if includeGroup {
		current.InteractionGroupID, err = s.interactionGroupID(tx, current.ID)
		if err != nil {
			return repositoryentity.Repository{}, err
		}
	}
	current.ViewerRole = role
	return current, nil
}

// CanContribute reports whether the actor can still write to this owner in the transaction.
func (s *Store) CanContribute(tx *firestore.Transaction, id, owner, actor string) (bool, error) {
	return s.AllowsRepository(tx, id, owner, actor, authroles.WriteRepositoryContent)
}

func (s *Store) CanReadOwned(tx *firestore.Transaction, id, kind, owner, actor string) (bool, error) {
	if kind != "user" && kind != "organization" {
		return false, nil
	}
	current, err := decode(tx.Get(s.repositoryRef(id)))
	if err == repositoryentity.ErrNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if current.OwnerID != owner || current.Status != "ACTIVE" || strings.ToLower(string(current.OwnerType)) != kind {
		return false, nil
	}
	_, role, err := s.repositoryRole(tx, current, actor)
	return err == nil && role.Allows(authroles.ViewRepository), err
}

func (s *Store) RunAddressChange(ctx context.Context, actor, id string, change repositoryport.AddressChange) (repositoryentity.Repository, error) {
	if !s.ready() {
		return repositoryentity.Repository{}, repositoryentity.ErrUnavailable
	}
	ref := s.repositoryRef(id)
	var updated repositoryentity.Repository
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		current, err := decode(tx.Get(ref))
		if err != nil {
			return err
		}
		_, role, err := s.repositoryRole(tx, current, actor)
		if err != nil {
			return err
		}
		if current.Status != "ACTIVE" || !role.Allows(authroles.MaintainRepository) {
			return repositoryentity.ErrNotFound
		}
		current.ViewerRole = role
		updated, err = change(current)
		if err != nil {
			return err
		}
		return tx.Update(ref, []firestore.Update{
			{Path: "address", Value: addressDocument{CountryCode: updated.Address.CountryCode, PostalCode: updated.Address.PostalCode, AddressLine: updated.Address.AddressLine}},
			{Path: "version", Value: updated.Version},
			{Path: "updatedAt", Value: updated.UpdatedAt},
		})
	})
	if err != nil {
		return repositoryentity.Repository{}, err
	}
	return updated, nil
}

func (s *Store) GetByGroupID(ctx context.Context, group string) (repositoryentity.Repository, error) {
	if !lineid.ValidGroup(group) {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	snap, err := s.lineBindingRef(group).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	if err != nil {
		return repositoryentity.Repository{}, err
	}
	var b lineBindingDocument
	if err := snap.DataTo(&b); err != nil {
		return repositoryentity.Repository{}, err
	}
	if b.GroupID != group || b.Status != "ACTIVE" || !repositoryentity.ValidID(b.RepositoryID) {
		return repositoryentity.Repository{}, repositoryentity.ErrNotFound
	}
	repository, err := s.GetByID(ctx, b.RepositoryID)
	if err != nil {
		return repositoryentity.Repository{}, err
	}
	repository.InteractionGroupID = group
	return repository, nil
}

func (s *Store) interactionGroupID(tx *firestore.Transaction, repositoryID string) (string, error) {
	docs, err := tx.Documents(s.channel().Collection("repositoryLineBindings").Where("repositoryId", "==", repositoryID).Where("status", "==", "ACTIVE").Limit(2)).GetAll()
	if err != nil {
		return "", err
	}
	group := ""
	for _, snap := range docs {
		var binding lineBindingDocument
		if err := snap.DataTo(&binding); err != nil || binding.RepositoryID != repositoryID || !lineid.ValidGroup(binding.GroupID) {
			return "", repositoryentity.ErrUnavailable
		}
		if binding.Status != "ACTIVE" {
			continue
		}
		if group != "" {
			return "", repositoryentity.ErrUnavailable
		}
		group = binding.GroupID
	}
	return group, nil
}

type cursor struct{ Scope, ID string }

func (s *Store) ListVisible(ctx context.Context, user, value, ownerID string) (repositorydto.Page, error) {
	page := repositorydto.Page{Items: []repositoryentity.Repository{}}
	scope := firestorekey.Digest([]byte(s.ChannelID + ":" + user))
	if ownerID != "" {
		scope = firestorekey.JSONDigest([]string{s.ChannelID, user, ownerID})
	}
	c := cursor{}
	if value != "" {
		b, err := base64.RawURLEncoding.DecodeString(value)
		if len(value) > 1024 || err != nil || json.Unmarshal(b, &c) != nil || c.Scope != scope || !repositoryentity.ValidID(c.ID) {
			return page, repositoryentity.ErrCursor
		}
	}
	queries := []firestore.Query{s.channel().Collection("repositoryUsers").Doc(firestorekey.Digest([]byte(user))).Collection("repositories").Query}
	if s.OwnedOrganizations != nil {
		organizations, err := s.OwnedOrganizations(ctx, user)
		if err != nil {
			return page, err
		}
		for _, org := range organizations {
			if ownerID == "" || ownerID == org {
				queries = append(queries, s.channel().Collection("repositories").Where("ownerId", "==", org))
			}
		}
	}
	var ids []string
	for _, query := range queries {
		q := query.OrderBy(firestore.DocumentID, firestore.Asc)
		if c.ID != "" {
			q = q.StartAfter(c.ID)
		}
		docs, err := q.Limit(11).Documents(ctx).GetAll()
		if err != nil {
			return page, err
		}
		for _, doc := range docs {
			ids = append(ids, doc.Ref.ID)
		}
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) > 10 {
		b, err := json.Marshal(cursor{Scope: scope, ID: ids[9]})
		if err != nil {
			return page, err
		}
		page.NextCursor = base64.RawURLEncoding.EncodeToString(b)
		ids = ids[:10]
	}
	for _, id := range ids {
		r, err := s.visible(ctx, user, id, true)
		if err == repositoryentity.ErrNotFound || err == nil && ownerID != "" && r.OwnerID != ownerID {
			continue
		}
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, r)
	}
	return page, nil
}
