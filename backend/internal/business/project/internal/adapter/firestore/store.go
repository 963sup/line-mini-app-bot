package firestore

import (
	authorizationapp "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
	projectApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/dto"
	projectApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/port"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/writeoutcome"
)

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	firestoreutil "github.com/963sup/line-mini-app-bot/internal/platform/firestore"

	"cloud.google.com/go/firestore"

	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

type (
	AccessReaders struct {
		OrganizationScope  func(*firestore.Transaction, *firestore.DocumentRef, string) (organization.Scope, error)
		EnterpriseScope    func(*firestore.Transaction, *firestore.DocumentRef, string) (enterprise.Scope, error)
		ActiveAccount      func(*firestore.Transaction, string) (bool, error)
		OrganizationOwners func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, error)
		MemberGeneration   func(*firestore.Transaction, *firestore.DocumentRef, string, string) (int64, error)
		ActorTeams         func(*firestore.Transaction, *firestore.DocumentRef, string, string) ([]string, error)
		OrganizationTeam   func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	}
	SourceReaders struct {
		ReadReference    func(*firestore.Transaction, string, string, authorizationapp.RepositoryPermission) (bool, error)
		RepositoryAccess func(*firestore.Transaction, string, string, string, string) (bool, error)
		Issue            func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, string, error)
		Discussion       func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
		Object           func(*firestore.Transaction, *firestore.DocumentRef, string, string) (projectcontract.ObjectProgress, error)
	}
	Store struct {
		Access              AccessReaders
		Sources             SourceReaders
		OrganizationVisible func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
		Client              *firestore.Client
		ChannelID           string
	}
	grantDocument struct {
		SubjectType      string                   `firestore:"subjectType"`
		SubjectID        string                   `firestore:"subjectId"`
		Role             projectDomainEntity.Role `firestore:"role"`
		MemberGeneration int64                    `firestore:"memberGeneration,omitempty"`
	}
	projectDocument struct {
		Visibility    string                       `firestore:"visibility"`
		BaseRole      projectDomainEntity.Role     `firestore:"baseRole"`
		Grants        []grantDocument              `firestore:"grants"`
		Settings      projectDomainEntity.Settings `firestore:"settings"`
		SchemaVersion int64                        `firestore:"schemaVersion"`
		ID            string                       `firestore:"id"`

		OwnerID             string    `firestore:"ownerId"`
		DefaultRepositoryID string    `firestore:"defaultRepositoryId"`
		Title               string    `firestore:"title"`
		Body                string    `firestore:"body"`
		CreatorID           string    `firestore:"creatorId"`
		Version             int64     `firestore:"version"`
		CreatedAt           time.Time `firestore:"createdAt"`
		UpdatedAt           time.Time `firestore:"updatedAt"`
	}
)

func encodeProject(i projectDomainEntity.Project) projectDocument {
	grants := make([]grantDocument, len(i.Grants))
	for index, grant := range i.Grants {
		grants[index] = grantDocument(grant)
	}
	return projectDocument{Visibility: i.Visibility, BaseRole: i.BaseRole, Grants: grants, Settings: i.Settings, SchemaVersion: 1, ID: i.ID, OwnerID: i.OwnerID, DefaultRepositoryID: i.DefaultRepositoryID, Title: i.Title, Body: i.Body, CreatorID: i.CreatorID, Version: i.Version, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt}
}

func (d projectDocument) belongsTo(scope projectApplicationPort.Scope) bool {
	return projectDomainEntity.ValidTypedOwner(scope.OwnerType, d.OwnerID) && d.OwnerID == scope.OwnerID && (d.DefaultRepositoryID == "" || projectDomainEntity.ValidID(d.DefaultRepositoryID))
}

func decodeProject(snap *firestore.DocumentSnapshot, err error, scope projectApplicationPort.Scope) (projectDomainEntity.Project, error) {
	if status.Code(err) == codes.NotFound {
		return projectDomainEntity.Project{}, projectcontract.ErrNotFound
	}
	if err != nil {
		return projectDomainEntity.Project{}, err
	}
	var d projectDocument
	if e := snap.DataTo(&d); e != nil {
		return projectDomainEntity.Project{}, e
	}
	c, e := projectDomainEntity.Normalize(projectDomainEntity.Content{Title: d.Title, Body: d.Body})
	if e != nil || d.SchemaVersion != 1 || d.ID != snap.Ref.ID || !projectDomainEntity.ValidID(d.ID) || !d.belongsTo(scope) || c.Title != d.Title || c.Body != d.Body || d.CreatorID == "" || d.Version < 1 || d.Version > projectDomainEntity.MaxVersion || d.CreatedAt.IsZero() || d.UpdatedAt.Before(d.CreatedAt) {
		return projectDomainEntity.Project{}, projectDomainEntity.ErrUnavailable
	}
	grants := make([]projectDomainEntity.Grant, len(d.Grants))
	for index, grant := range d.Grants {
		grants[index] = projectDomainEntity.Grant(grant)
	}
	return projectDomainEntity.Project{Visibility: d.Visibility, BaseRole: d.BaseRole, Grants: grants, Settings: d.Settings, ID: d.ID, DefaultRepositoryID: d.DefaultRepositoryID, OwnerID: d.OwnerID, Title: d.Title, Body: d.Body, CreatorID: d.CreatorID, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}, nil
}

func (s *Store) ownerDoc(kind, id string) *firestore.DocumentRef {
	collection := "users"
	if kind == "organization" {
		collection = "organizations"
	}
	return s.Client.Collection("channels").Doc(s.ChannelID).Collection(collection).Doc(id)
}

func (s *Store) channel() *firestore.DocumentRef {
	return s.Client.Collection("channels").Doc(s.ChannelID)
}

func (s *Store) ready() bool { return s != nil && s.Client != nil && s.ChannelID != "" }
func (s *Store) AuthorizeOrganization(ctx context.Context, actor, owner string) error {
	return s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return s.checkProjectOwner(tx, projectApplicationPort.Scope{OwnerType: "organization", OwnerID: owner, Actor: actor}, s.ownerDoc("organization", owner))
	})
}

func (s *Store) checkProjectOwner(tx *firestore.Transaction, r projectApplicationPort.Scope, parent *firestore.DocumentRef) error {
	scope := authorizationapp.OwnerScope{OwnerID: r.OwnerID}
	denied := projectcontract.ErrNotFound
	switch {
	case r.OwnerType == "user" && projectDomainEntity.ValidTypedOwner(r.OwnerType, r.OwnerID):
		scope.Type = authorizationapp.Personal
		denied = projectDomainEntity.ErrForbidden
	case r.OwnerType == "organization" && projectDomainEntity.ValidTypedOwner("organization", r.OwnerID):
		scope.Type = authorizationapp.Organization
	default:
		return denied
	}
	if r.Actor != "" {
		if s.Access.ActiveAccount == nil {
			return projectDomainEntity.ErrUnavailable
		}
		active, err := s.Access.ActiveAccount(tx, r.Actor)
		if err != nil {
			return err
		}
		if !active {
			return denied
		}
	}
	allowed, err := scope.Participates(r.Actor, func(id, actor string) (bool, error) {
		if s.OrganizationVisible == nil {
			return false, projectDomainEntity.ErrUnavailable
		}
		return s.OrganizationVisible(tx, parent.Parent.Parent, id, actor)
	})
	if status.Code(err) == codes.NotFound || err == nil && !allowed {
		return denied
	}
	return err
}

func applyListCursor(q firestore.Query, token string, scope any) (firestore.Query, error) {
	if token != "" {
		last, ok := firestorekey.DecodeCursor(token, scope)
		if !ok || !projectDomainEntity.ValidID(last) {
			return q, projectDomainEntity.ErrInput
		}
		q = q.StartAfter(last)
	}
	return q, nil
}

// CheckReference validates project visibility in the transaction that records its use.
func (s *Store) CheckReference(tx *firestore.Transaction, actor, ownerType, ownerID, id string) error {
	if !projectDomainEntity.ValidTypedOwner(ownerType, ownerID) || !projectDomainEntity.ValidID(id) {
		return projectcontract.ErrNotFound
	}
	scope := projectApplicationPort.Scope{OwnerType: ownerType, OwnerID: ownerID, Actor: actor}
	parent := s.ownerDoc(ownerType, ownerID)
	snap, err := tx.Get(parent.Collection("projects").Doc(id))
	_, err = s.readProject(tx, snap, err, scope)
	return err
}

func (s *Store) Get(ctx context.Context, r projectApplicationPort.Scope, id string) (result projectDomainEntity.Project, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
	}
	parent := s.ownerDoc(r.OwnerType, r.OwnerID)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, e := tx.Get(parent.Collection("projects").Doc(id))
		result, e = s.readProject(tx, snap, e, r)
		if e != nil {
			return e
		}
		links, e := tx.Documents(snap.Ref.Collection("linkedRepositories").Select()).GetAll()
		if e != nil {
			return e
		}
		result.LinkedRepositoryIDs = make([]string, 0, len(links))
		for _, link := range links {
			result.LinkedRepositoryIDs = append(result.LinkedRepositoryIDs, link.Ref.ID)
		}
		return nil
	}, firestore.ReadOnly)
	if err != nil {
		return projectDomainEntity.Project{}, err
	}
	return result, nil
}

func (s *Store) List(ctx context.Context, r projectApplicationPort.Scope, actor, token string) (result projectApplicationDto.Page, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	result.Items = []projectDomainEntity.Project{}
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
	}
	parent := s.ownerDoc(r.OwnerType, r.OwnerID)
	scope := []string{s.ChannelID, r.OwnerType, r.OwnerID, actor}
	q, e := applyListCursor(parent.Collection("projects").OrderBy(firestore.DocumentID, firestore.Asc), token, scope)
	if e != nil {
		return result, e
	}
	e = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		result = projectApplicationDto.Page{Items: []projectDomainEntity.Project{}}
		if actor != r.Actor {
			return projectDomainEntity.ErrForbidden
		}
		rows := tx.Documents(q)
		defer rows.Stop()
		for {
			snap, err := rows.Next()
			if err == iterator.Done {
				if len(result.Items) == 0 && token == "" {
					return s.checkProjectOwner(tx, r, parent)
				}
				return nil
			}
			if err != nil {
				return err
			}
			p, err := s.readProject(tx, snap, nil, r)
			if errors.Is(err, projectcontract.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if len(result.Items) == 20 {
				result.NextCursor = firestorekey.EncodeCursor(scope, result.Items[19].ID)
				return nil
			}
			result.Items = append(result.Items, p)
		}
	}, firestore.ReadOnly)
	if e != nil {
		return projectApplicationDto.Page{}, e
	}
	return result, nil
}

type projectReceipt struct {
	ID            string `firestore:"id"`
	PayloadHash   string `firestore:"payloadHash"`
	SchemaVersion int64  `firestore:"schemaVersion"`
}

func (s *Store) Create(ctx context.Context, r projectApplicationPort.Scope, actor, key string, c projectDomainEntity.Content) (result projectDomainEntity.Project, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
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
	}{1, c.Title, c.Body})
	if c.CopyProjectID != "" {
		payload = firestorekey.JSONDigest([]string{payload, c.CopyOwnerType, c.CopyOwnerID, c.CopyProjectID})
	}
	parent := s.ownerDoc(r.OwnerType, r.OwnerID)
	creationScope := r.DefaultRepositoryID
	if creationScope == "" {
		creationScope = "without-source"
	}
	receipt := parent.Collection("projectCreationScopes").Doc(creationScope).Collection("receipts").Doc(firestorekey.JSONDigest([]string{actor, key}))
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		if e := s.checkProjectOwner(tx, r, parent); e != nil {
			return e
		}
		if r.DefaultRepositoryID != "" {
			if e := s.checkSourceRepository(tx, r.Actor, projectDomainEntity.Source{ID: r.DefaultRepositoryID, OwnerType: r.OwnerType, OwnerID: r.OwnerID}); e != nil {
				return e
			}
		}
		snap, e := tx.Get(receipt)
		if e == nil {
			var d projectReceipt
			if e := snap.DataTo(&d); e != nil {
				return e
			}
			if d.SchemaVersion != 1 || !projectDomainEntity.ValidID(d.ID) {
				return projectDomainEntity.ErrUnavailable
			}
			if d.PayloadHash != payload {
				return projectDomainEntity.ErrCreationConflict
			}
			id = d.ID
			return nil
		}
		if status.Code(e) != codes.NotFound {
			return e
		}
		var settings projectDomainEntity.Settings
		if c.CopyProjectID != "" {
			sourceOwner := s.ownerDoc(c.CopyOwnerType, c.CopyOwnerID)
			sourceScope := projectApplicationPort.Scope{OwnerType: c.CopyOwnerType, OwnerID: c.CopyOwnerID, Actor: actor}
			sourceProject := sourceOwner.Collection("projects").Doc(c.CopyProjectID)
			snapshot, err := tx.Get(sourceProject)
			source, err := s.readProject(tx, snapshot, err, sourceScope)
			if err != nil {
				return err
			}
			settings = source.Settings
		}
		i := projectDomainEntity.Project{ID: id, DefaultRepositoryID: r.DefaultRepositoryID, OwnerID: r.OwnerID, Title: c.Title, Body: c.Body, CreatorID: actor, Version: 1, CreatedAt: now, UpdatedAt: now}
		i.Settings = settings
		i.Visibility, i.BaseRole = "private", projectDomainEntity.None
		if r.OwnerType == "organization" {
			if s.Access.MemberGeneration == nil {
				return projectDomainEntity.ErrUnavailable
			}
			generation, err := s.Access.MemberGeneration(tx, s.channel(), r.OwnerID, actor)
			if err != nil {
				return err
			}
			if generation < 1 {
				return projectDomainEntity.ErrForbidden
			}
			i.Grants = []projectDomainEntity.Grant{{SubjectType: "user", SubjectID: actor, Role: projectDomainEntity.Write, MemberGeneration: generation}}
		}
		if e := tx.Create(parent.Collection("projects").Doc(id), encodeProject(i)); e != nil {
			return e
		}
		if r.DefaultRepositoryID != "" {
			if e := tx.Create(parent.Collection("projects").Doc(id).Collection("linkedRepositories").Doc(r.DefaultRepositoryID), map[string]any{"repositoryKey": firestorekey.Encode(s.ChannelID, r.DefaultRepositoryID)}); e != nil {
				return e
			}
		}
		return tx.Create(receipt, projectReceipt{id, payload, 1})
	})
	if err != nil {
		return result, err
	}
	return writeoutcome.AfterCommit(s.Get(ctx, r, id))
}

type projectChange struct {
	ActorID string    `firestore:"actorId"`
	Version int64     `firestore:"version"`
	At      time.Time `firestore:"at"`
	Action  string    `firestore:"action"`
}

func writeProjectChange(tx *firestore.Transaction, ref *firestore.DocumentRef, current, result projectDomainEntity.Project, actor, action string) error {
	if result.Version == current.Version {
		return nil
	}
	result.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if result.UpdatedAt.Before(current.UpdatedAt) {
		result.UpdatedAt = current.UpdatedAt
	}
	if e := tx.Set(ref, encodeProject(result)); e != nil {
		return e
	}
	return tx.Create(ref.Collection("changes").Doc(strconv.FormatInt(result.Version, 10)), projectChange{actor, result.Version, result.UpdatedAt, action})
}

func (s *Store) RunUpdate(ctx context.Context, r projectApplicationPort.Scope, id string, update func(projectApplicationPort.UpdateWork) error) (result projectDomainEntity.Project, err error) {
	defer func() { err = firestoreutil.NormalizeContextError(err) }()
	if !s.ready() {
		return result, projectDomainEntity.ErrUnavailable
	}
	if r.DefaultRepositoryID == "" {
		value, e := s.Get(ctx, r, id)
		if e != nil {
			return result, e
		}
		r.DefaultRepositoryID = value.DefaultRepositoryID
	}
	parent := s.ownerDoc(r.OwnerType, r.OwnerID)
	ref := parent.Collection("projects").Doc(id)
	err = s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return update(projectUpdateWork{store: s, tx: tx, ref: ref, scope: r})
	})
	if err != nil {
		return result, err
	}
	return writeoutcome.AfterCommit(s.Get(ctx, r, id))
}

type projectUpdateWork struct {
	store *Store
	tx    *firestore.Transaction
	ref   *firestore.DocumentRef
	scope projectApplicationPort.Scope
}

func (w projectUpdateWork) Current() (projectDomainEntity.Project, error) {
	snap, err := w.tx.Get(w.ref)
	return w.store.readProject(w.tx, snap, err, w.scope)
}

func (w projectUpdateWork) ReadItem(id string) (projectDomainEntity.Reference, error) {
	snap, err := w.tx.Get(w.ref.Collection("items").Doc(id))
	if status.Code(err) == codes.NotFound {
		return projectDomainEntity.Reference{}, projectcontract.ErrNotFound
	}
	if err != nil {
		return projectDomainEntity.Reference{}, err
	}
	doc, err := decodeItem(snap, w.ref.ID)
	if err != nil {
		return projectDomainEntity.Reference{}, err
	}
	if w.store.Sources.ReadReference == nil {
		return projectDomainEntity.Reference{}, projectDomainEntity.ErrUnavailable
	}
	allowed, err := w.store.Sources.ReadReference(w.tx, doc.SourceRepositoryID, w.scope.Actor, referenceReadPermission(doc.SourceType))
	if err != nil {
		return projectDomainEntity.Reference{}, err
	}
	if !allowed {
		return projectDomainEntity.Reference{}, projectcontract.ErrNotFound
	}
	if err := requireProjectLink(w.tx, w.ref, doc.SourceRepositoryID); err != nil {
		return projectDomainEntity.Reference{}, err
	}
	if _, err := w.store.readReference(w.tx, itemReference(doc)); err != nil {
		return projectDomainEntity.Reference{}, err
	}
	return itemReference(doc), nil
}

func (w projectUpdateWork) RepositoryLinked(id string) (bool, error) {
	_, err := w.tx.Get(w.ref.Collection("linkedRepositories").Doc(id))
	if status.Code(err) == codes.NotFound {
		return false, nil
	}
	return err == nil, err
}

func (w projectUpdateWork) CheckLinkSource(id string) error {
	if w.store.Sources.RepositoryAccess == nil {
		return projectDomainEntity.ErrUnavailable
	}
	ok, err := w.store.Sources.RepositoryAccess(w.tx, id, w.scope.SelectedSource.OwnerType, w.scope.SelectedSource.OwnerID, w.scope.Actor)
	if err != nil {
		return err
	}
	if !ok {
		return projectDomainEntity.ErrForbidden
	}
	return nil
}

func (w projectUpdateWork) Save(actor string, previous, updated projectDomainEntity.Project, changes projectApplicationPort.UpdateWrites) error {
	if changes.ItemID != "" {
		item := w.ref.Collection("items").Doc(changes.ItemID)
		if err := w.tx.Update(item, []firestore.Update{{Path: "itemStatus", Value: changes.ItemStatus}, {Path: "archived", Value: changes.ItemArchived}}); err != nil {
			return err
		}
	}
	if changes.RepositoryID != "" {
		link := w.ref.Collection("linkedRepositories").Doc(changes.RepositoryID)
		if changes.LinkRepository {
			if err := w.tx.Create(link, map[string]any{"repositoryKey": firestorekey.Encode(w.store.ChannelID, changes.RepositoryID)}); err != nil {
				return err
			}
		} else if err := w.tx.Delete(link); err != nil {
			return err
		}
	}
	return writeProjectChange(w.tx, w.ref, previous, updated, actor, "update")
}

func (s *Store) CountRepositoryProjects(tx *firestore.Transaction, actor, kind, ownerID, repositoryID string) (int64, int64, error) {
	if !projectDomainEntity.ValidTypedOwner(kind, ownerID) {
		return 0, 0, nil
	}
	scope := projectApplicationPort.Scope{OwnerType: kind, OwnerID: ownerID, Actor: actor}
	initials, err := tx.Documents(s.ownerDoc(kind, ownerID).Collection("projects").Where("defaultRepositoryId", "==", repositoryID)).GetAll()
	if err != nil {
		return 0, 0, err
	}
	var initial int64
	initialAccess := make(map[string]bool, len(initials))
	for _, row := range initials {
		_, err := s.readProject(tx, row, nil, scope)
		if err != nil && !errors.Is(err, projectcontract.ErrNotFound) {
			return 0, 0, err
		}
		initialAccess[row.Ref.Path] = err == nil
		if err == nil {
			initial++
		}
	}
	channel := s.channel()
	q := s.Client.CollectionGroup("linkedRepositories").Where("repositoryKey", "==", firestorekey.Encode(s.ChannelID, repositoryID)).Select()
	rows, err := tx.Documents(q).GetAll()
	if err != nil {
		return 0, 0, err
	}
	var count int64
	for _, row := range rows {
		project := row.Ref.Parent.Parent
		if project == nil || project.Parent.ID != "projects" || row.Ref.ID != repositoryID {
			continue
		}
		if allowed, checked := initialAccess[project.Path]; checked {
			if allowed {
				count++
			}
			continue
		}
		owner := project.Parent.Parent
		if owner == nil || owner.Parent.Parent == nil || owner.Parent.Parent.Path != channel.Path {
			continue
		}
		var ownerType string
		switch owner.Parent.ID {
		case "users":
			ownerType = "user"
		case "organizations":
			ownerType = "organization"
		default:
			continue
		}
		snap, err := tx.Get(project)
		_, err = s.readProject(tx, snap, err, projectApplicationPort.Scope{OwnerType: ownerType, OwnerID: owner.ID, Actor: actor})
		if errors.Is(err, projectcontract.ErrNotFound) {
			continue
		}
		if err != nil {
			return 0, 0, err
		}
		count++
	}
	return initial, count, nil
}
