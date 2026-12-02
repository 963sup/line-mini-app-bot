package organizationdb

import (
	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/dto"
	organizationapp "github.com/963sup/line-mini-app-bot/internal/business/organization/application"
	organizationdto "github.com/963sup/line-mini-app-bot/internal/business/organization/application/dto"
	organizationApplicationQuery "github.com/963sup/line-mini-app-bot/internal/business/organization/application/query"
	organizationentity "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/organization/domain/organizationid"
)

import (
	"context"
	"errors"
	"strings"

	"cloud.google.com/go/firestore"
	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership/domain"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type organizationDocument struct {
	Name       string `firestore:"name"`
	Disabled   bool   `firestore:"disabled"`
	Enterprise string `firestore:"enterpriseId"`
}

// MembershipScope reads the resource facts used for qualification in the caller's transaction.
func MembershipScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (name string, disabled bool, err error) {
	scope, err := ResourceScope(tx, root, id)
	return scope.Name, scope.Disabled, err
}

func ResourceScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (organizationdto.Scope, error) {
	doc, err := firestoretx.Read[organizationDocument](tx, root.Collection("organizations").Doc(id))
	return organizationdto.Scope{Name: doc.Name, EnterpriseID: doc.Enterprise, Disabled: doc.Disabled}, err
}

type Store struct {
	EnterpriseScope  func(*firestore.Transaction, *firestore.DocumentRef, string) (enterprisedto.Scope, error)
	OpenOrganization func(*firestore.Transaction, *firestore.DocumentRef, string, string) error
	FormalRoster     func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, error)
	ParentIDs        func(*firestore.Transaction, *firestore.DocumentRef, string, string) ([]string, error)

	OrganizationMember func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	DB                 *firestore.Client
	Channel            string
	// EnterpriseNavigation reads facts using the current Firestore transaction.
	EnterpriseNavigation func(*firestore.Transaction, *firestore.DocumentRef, string) (map[string]string, bool, error)
	CanCreateEnterprise  func(*firestore.Transaction, *firestore.DocumentRef, string) (bool, error)
	CreateEnterprise     func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) error
}

// CanAccessOrganization exposes only the organization membership decision required by
// another bounded context; repository ownership rules remain in Repository.
func (s Store) CanAccessOrganization(ctx context.Context, ownerID, actor string) (bool, error) {
	if !organizationid.Valid(ownerID) || actor == "" {
		return false, nil
	}
	result, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, organizationentity.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*bool, error) {
		allowed, err := s.VisibleTo(tx, root, ownerID, actor)
		return &allowed, err
	})
	if errors.Is(err, organizationentity.ErrNotFound) {
		return false, nil
	}
	return result != nil && *result, err
}

// VisibleTo can participate in a repository read or write transaction.
func (s Store) VisibleTo(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID, actor string) (bool, error) {
	doc, err := firestoretx.Read[organizationDocument](tx, root.Collection("organizations").Doc(organizationID))
	if status.Code(err) == codes.NotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return s.organizationVisible(tx, root, organizationID, actor, doc)
}

func (s Store) organizationVisible(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string, doc organizationDocument) (bool, error) {
	if !doc.Disabled && s.OrganizationMember != nil {
		return s.OrganizationMember(tx, root, id, actor)
	}
	return false, nil
}

// SelectedOrganization reads the actor's preference and qualification in the
// caller's transaction. An empty result selects personal ownership.
func (s Store) SelectedOrganization(tx *firestore.Transaction, root *firestore.DocumentRef, actor string) (string, error) {
	pref, err := tx.Get(root.Collection("organizationPreferences").Doc(firestorekey.Digest([]byte(actor))))
	if status.Code(err) == codes.NotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	value, err := pref.DataAt("organizationId")
	if err != nil {
		return "", err
	}
	id, _ := value.(string)
	if !organizationid.Valid(id) {
		return "", organizationentity.ErrInvalid
	}
	visible, err := s.VisibleTo(tx, root, id, actor)
	if !visible || err != nil {
		return "", err
	}
	return id, nil
}

func (s Store) Context(ctx context.Context, user string, preference string, write bool) (*organizationdto.Context, error) {
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, organizationentity.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*organizationdto.Context, error) {
		if write && !organizationid.Valid(preference) {
			return nil, organizationentity.ErrInvalid
		}
		orgs := root.Collection("organizations")
		pref := root.Collection("organizationPreferences").Doc(firestorekey.Digest([]byte(user)))
		var docs []*firestore.DocumentSnapshot
		if s.ParentIDs != nil {
			ids, err := s.ParentIDs(tx, root, "organization", user)
			if err != nil {
				return nil, err
			}
			for _, id := range ids {
				doc, err := tx.Get(orgs.Doc(id))
				if status.Code(err) == codes.NotFound {
					continue
				}
				if err != nil {
					return nil, err
				}
				docs = append(docs, doc)
			}
		}
		rows := make([]organizationdto.VisibleOrganization, 0, len(docs))
		labels := map[string]*string{}
		for _, d := range docs {
			var o organizationDocument
			if err := d.DataTo(&o); err != nil {
				return nil, err
			}
			if o.Disabled {
				continue
			}
			row := organizationdto.VisibleOrganization{ID: d.Ref.ID, Name: o.Name}
			if o.Enterprise != "" {
				label, known := labels[o.Enterprise]
				if !known {
					if s.EnterpriseScope == nil {
						return nil, errors.New("enterprise scope unavailable")
					}
					ent, err := s.EnterpriseScope(tx, root, o.Enterprise)
					if err != nil && status.Code(err) != codes.NotFound {
						return nil, err
					}
					if err == nil && !ent.Disabled {
						label = &ent.Name
					}
					labels[o.Enterprise] = label
				}
				if label == nil {
					row.HiddenEnterprise = true
				} else {
					row.EnterpriseID, row.EnterpriseName = o.Enterprise, *label
				}
			}
			rows = append(rows, row)
		}
		selected := preference
		if !write {
			d, err := tx.Get(pref)
			if err == nil {
				value, err := d.DataAt("organizationId")
				if err != nil {
					return nil, err
				}
				selected, _ = value.(string)
			} else if status.Code(err) != codes.NotFound {
				return nil, err
			}
		}
		var enterprises map[string]string
		var canCreateEnterprise bool
		if s.EnterpriseNavigation != nil {
			var err error
			enterprises, canCreateEnterprise, err = s.EnterpriseNavigation(tx, root, user)
			if err != nil {
				return nil, err
			}
		}
		result := organizationApplicationQuery.BuildContextWithNavigation(rows, selected, enterprises, canCreateEnterprise)
		if write {
			if result.Selected == nil || result.Selected.ID != selected {
				return nil, organizationentity.ErrNotFound
			}
			return &result, tx.Set(pref, map[string]any{"organizationId": selected})
		}
		return &result, nil
	})
}

func (s Store) Create(ctx context.Context, user string, name string) (*organizationentity.Organization, error) {
	id := uuid.NewString()
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, organizationentity.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*organizationentity.Organization, error) {
		return s.createOrganization(tx, root, user, id, strings.TrimSpace(name))
	})
}

func (s Store) createOrganization(tx *firestore.Transaction, root *firestore.DocumentRef, user, id, name string) (*organizationentity.Organization, error) {
	if name == "" || len([]rune(name)) > 120 {
		return nil, organizationentity.ErrInvalid
	}
	resource, err := membershipdomain.NewResourceRef(root.ID, "organization", id)
	if err != nil {
		return nil, organizationentity.ErrInvalid
	}
	opening, err := membershipdomain.OpenScope(resource, user)
	if err != nil {
		return nil, organizationentity.ErrInvalid
	}
	org := &organizationentity.Organization{ID: opening.Resource().ID(), OwnerUserID: opening.OwnerID(), Name: name}
	fields := map[string]any{"createdBy": user, "name": name}
	if s.OpenOrganization == nil {
		return nil, errors.New("organization membership unavailable")
	}
	if err := s.OpenOrganization(tx, root, id, user); err != nil {
		return nil, err
	}
	if err := createOwner(tx, root, id, user); err != nil {
		return nil, err
	}
	return org, tx.Create(root.Collection("organizations").Doc(org.ID), fields)
}

func (s Store) RunOwnershipTransfer(ctx context.Context, organizationID string, transfer func(organizationapp.OwnershipWork) (*organizationentity.Organization, error)) (*organizationentity.Organization, error) {
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, organizationentity.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*organizationentity.Organization, error) {
		if !organizationid.Valid(organizationID) {
			return nil, organizationentity.ErrInvalid
		}
		return transfer(&ownershipWork{store: s, tx: tx, ref: root.Collection("organizations").Doc(organizationID)})
	})
}

type ownershipWork struct {
	store Store
	tx    *firestore.Transaction
	ref   *firestore.DocumentRef
}

func (w *ownershipWork) Load() (organizationentity.Organization, []string, bool, error) {
	doc, err := firestoretx.Read[organizationDocument](w.tx, w.ref)
	if err != nil {
		return organizationentity.Organization{}, nil, false, err
	}
	org := organizationentity.Organization{ID: w.ref.ID, Name: doc.Name}
	if !doc.Disabled && w.store.FormalRoster != nil {
		root := w.ref.Parent.Parent
		owner, err := w.store.FormalOwner(w.tx, root, w.ref.ID)
		if err != nil || owner == "" {
			return org, nil, false, err
		}
		org.OwnerUserID = owner
		members, err := w.store.FormalRoster(w.tx, root, w.ref.ID)
		return org, members, true, err
	}
	return org, nil, false, nil
}

func (w ownershipWork) SaveOwner(previous, successor string) error {
	return w.tx.Update(ownerState(w.ref.Parent.Parent, w.ref.ID), []firestore.Update{{Path: "ownerUserId", Value: successor}, {Path: "membershipOwnerVersion", Value: firestore.Increment(1)}})
}

func ownerState(root *firestore.DocumentRef, id string) *firestore.DocumentRef {
	return root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", id))
}

func createOwner(tx *firestore.Transaction, root *firestore.DocumentRef, id, owner string) error {
	return tx.Create(ownerState(root, id), map[string]any{"ownerUserId": owner, "membershipOwnerVersion": 1})
}

func OwnerRevision(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (string, int64, error) {
	snap, err := tx.Get(ownerState(root, id))
	if err != nil {
		return "", 0, err
	}
	var state struct {
		Owner   string `firestore:"ownerUserId"`
		Version int64  `firestore:"membershipOwnerVersion"`
	}
	err = snap.DataTo(&state)
	return state.Owner, state.Version, err
}

func (s Store) FormalOwner(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (string, error) {
	owner, _, err := OwnerRevision(tx, root, id)
	if status.Code(err) == codes.NotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if s.OrganizationMember == nil || owner == "" {
		return "", nil
	}
	ok, err := s.OrganizationMember(tx, root, id, owner)
	if !ok {
		return "", err
	}
	return owner, err
}

// OwnedOrganizations returns candidate owners for repository discovery.
func (s Store) OwnedOrganizations(ctx context.Context, actor string) ([]string, error) {
	var owned []string
	err := s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		root := s.DB.Collection("channels").Doc(s.Channel)
		ids, err := s.ParentIDs(tx, root, "organization", actor)
		if err != nil {
			return err
		}
		owned = nil
		for _, id := range ids {
			owner, err := s.FormalOwner(tx, root, id)
			if err != nil {
				return err
			}
			if owner == actor {
				owned = append(owned, id)
			}
		}
		return nil
	}, firestore.ReadOnly)
	return owned, err
}
