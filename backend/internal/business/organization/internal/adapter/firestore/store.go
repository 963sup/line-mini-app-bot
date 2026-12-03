package organizationdb

import (
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
	organizationdto "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/application/dto"
	organizationApplicationQuery "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/application/query"
	organizationentity "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/domain/entity"
)

import (
	"context"
	"errors"
	"slices"
	"strings"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/membership"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type organizationDocument struct {
	BaseRole               auth.RepositoryRole `firestore:"baseRole"`
	BasePermissionVersion  int64               `firestore:"basePermissionVersion"`
	Name                   string              `firestore:"name"`
	Disabled               bool                `firestore:"disabled"`
	EnterpriseLinkRevision int64               `firestore:"enterpriseLinkRevision"`
	Enterprise             string              `firestore:"enterpriseId"`
}

// MembershipScope reads the resource facts used for qualification in the caller's transaction.
func MembershipScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (name string, disabled bool, err error) {
	scope, err := ResourceScope(tx, root, id)
	return scope.Name, scope.Disabled, err
}

func ResourceScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (organization.Scope, error) {
	doc, err := firestoretx.Read[organizationDocument](tx, root.Collection("organizations").Doc(id))
	return organization.Scope{Name: doc.Name, EnterpriseID: doc.Enterprise, EnterpriseLinkRevision: doc.EnterpriseLinkRevision, Disabled: doc.Disabled}, err
}

type Store struct {
	EnterpriseScope  func(*firestore.Transaction, *firestore.DocumentRef, string) (enterprisedto.Scope, error)
	OpenOrganization func(*firestore.Transaction, *firestore.DocumentRef, string, string) error
	ActiveAccount    func(*firestore.Transaction, string) (bool, error)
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
	if !organization.ValidID(ownerID) || actor == "" {
		return false, nil
	}
	result, err := firestoretx.RunChannel(ctx, s.DB, s.Channel, organization.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*bool, error) {
		allowed, err := s.VisibleTo(tx, root, ownerID, actor)
		return &allowed, err
	})
	if errors.Is(err, organization.ErrNotFound) {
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
	if !organization.ValidID(id) {
		return "", organization.ErrInvalid
	}
	visible, err := s.VisibleTo(tx, root, id, actor)
	if !visible || err != nil {
		return "", err
	}
	return id, nil
}

func (s Store) Context(ctx context.Context, user string, preference string, write bool) (*organizationdto.Context, error) {
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, organization.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*organizationdto.Context, error) {
		if write && !organization.ValidID(preference) {
			return nil, organization.ErrInvalid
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
				return nil, organization.ErrNotFound
			}
			return &result, tx.Set(pref, map[string]any{"organizationId": selected})
		}
		return &result, nil
	})
}

func (s Store) Create(ctx context.Context, user, name, requestID string) (*organizationentity.Organization, error) {
	key, err := uuid.Parse(requestID)
	if err != nil || key.Version() != 4 || key.Variant() != uuid.RFC4122 || key.String() != requestID {
		return nil, organization.ErrInvalid
	}
	id := uuid.NewString()
	name = strings.TrimSpace(name)
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, organization.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*organizationentity.Organization, error) {
		if s.ActiveAccount != nil {
			active, err := s.ActiveAccount(tx, user)
			if err != nil {
				return nil, err
			}
			if !active {
				return nil, organization.ErrNotFound
			}
		}
		receipt := root.Collection("organizationCreationRequests").Doc(firestorekey.Encode(user, requestID))
		prior, err := tx.Get(receipt)
		if err == nil {
			var command struct {
				Name string `firestore:"name"`
				ID   string `firestore:"organizationId"`
			}
			if err := prior.DataTo(&command); err != nil {
				return nil, err
			}
			doc, err := firestoretx.Read[organizationDocument](tx, root.Collection("organizations").Doc(command.ID))
			if status.Code(err) == codes.NotFound {
				return nil, organization.ErrNotFound
			}
			if err != nil {
				return nil, err
			}
			visible, err := s.organizationVisible(tx, root, command.ID, user, doc)
			if err != nil {
				return nil, err
			}
			if !visible {
				return nil, organization.ErrNotFound
			}
			if command.Name != name {
				return nil, organization.ErrConflict
			}
			return &organizationentity.Organization{ID: command.ID, Name: doc.Name}, nil
		}
		if status.Code(err) != codes.NotFound {
			return nil, err
		}
		created, err := s.createOrganization(tx, root, user, id, name)
		if err != nil {
			return nil, err
		}
		return created, tx.Create(receipt, map[string]any{"name": name, "organizationId": id})
	})
}

func (s Store) createOrganization(tx *firestore.Transaction, root *firestore.DocumentRef, user, id, name string) (*organizationentity.Organization, error) {
	if name == "" || len([]rune(name)) > 120 {
		return nil, organization.ErrInvalid
	}
	org := &organizationentity.Organization{ID: id, Name: name}
	fields := map[string]any{"createdBy": user, "name": name, "baseRole": auth.RoleNone, "basePermissionVersion": int64(1)}
	if s.OpenOrganization == nil {
		return nil, errors.New("organization membership unavailable")
	}
	if err := s.OpenOrganization(tx, root, id, user); err != nil {
		if errors.Is(err, membership.ErrInvalidIdentity) {
			return nil, organization.ErrInvalid
		}
		return nil, err
	}
	if err := createOwner(tx, root, id, user); err != nil {
		return nil, err
	}
	return org, tx.Create(root.Collection("organizations").Doc(org.ID), fields)
}

func ownerState(root *firestore.DocumentRef, id string) *firestore.DocumentRef {
	return root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", id))
}

func createOwner(tx *firestore.Transaction, root *firestore.DocumentRef, id, owner string) error {
	return tx.Create(ownerState(root, id), map[string]any{"ownerUserIds": []string{owner}, "membershipOwnerVersion": 1})
}

// ownerRevision reads the Organization-owned owner collection and governance version.
func ownerRevision(tx *firestore.Transaction, root *firestore.DocumentRef, id string) ([]string, int64, error) {
	snap, err := tx.Get(ownerState(root, id))
	if status.Code(err) == codes.NotFound {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	var state struct {
		Owners  []string `firestore:"ownerUserIds"`
		Version int64    `firestore:"membershipOwnerVersion"`
	}
	if err := snap.DataTo(&state); err != nil {
		return nil, 0, err
	}
	if state.Version < 1 || state.Version >= 1<<53 {
		return nil, 0, nil
	}
	slices.Sort(state.Owners)
	return slices.Compact(state.Owners), state.Version, nil
}

func (s Store) EffectiveOwners(tx *firestore.Transaction, root *firestore.DocumentRef, id string) ([]string, int64, error) {
	assigned, revision, err := ownerRevision(tx, root, id)
	if err != nil {
		return nil, 0, err
	}
	effective := make([]string, 0, len(assigned))
	for _, candidate := range assigned {
		if s.OrganizationMember == nil {
			break
		}
		member, err := s.OrganizationMember(tx, root, id, candidate)
		if err != nil {
			return nil, 0, err
		}
		if !member {
			continue
		}
		if s.ActiveAccount != nil {
			active, err := s.ActiveAccount(tx, candidate)
			if err != nil {
				return nil, 0, err
			}
			if !active {
				continue
			}
		}
		effective = append(effective, candidate)
	}
	return effective, revision, nil
}

func (s Store) FormalOwners(tx *firestore.Transaction, root *firestore.DocumentRef, id string) ([]string, error) {
	scope, err := ResourceScope(tx, root, id)
	if status.Code(err) == codes.NotFound || err == nil && scope.Disabled {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	owners, _, err := s.EffectiveOwners(tx, root, id)
	return owners, err
}

// RepositoryOrganizations returns candidate organizations for the actor's repository list.
func (s Store) RepositoryOrganizations(ctx context.Context, actor string) ([]string, error) {
	if s.ParentIDs == nil {
		return nil, nil
	}
	var candidates []string
	err := s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		root := s.DB.Collection("channels").Doc(s.Channel)
		ids, err := s.ParentIDs(tx, root, "organization", actor)
		if err != nil {
			return err
		}
		candidates = nil
		for _, id := range ids {
			member, err := s.VisibleTo(tx, root, id, actor)
			if err != nil {
				return err
			}
			if member {
				candidates = append(candidates, id)
			}
		}
		return nil
	}, firestore.ReadOnly)
	return candidates, err
}
