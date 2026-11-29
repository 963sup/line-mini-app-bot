package organizationdb

import (
	organizationapp "github.com/963sup/line-mini-app-bot/internal/business/organization/application"
	organizationApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/organization/application/dto"
	organizationApplicationQuery "github.com/963sup/line-mini-app-bot/internal/business/organization/application/query"
	organizationDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
)

import (
	"context"
	"errors"
	"strings"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/firestore"
	membership "github.com/963sup/line-mini-app-bot/internal/business/membership/domain"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Store struct {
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

// CanAccessOwner exposes only the organization membership decision required by
// another bounded context; repository ownership rules remain in Repository.
func (s Store) CanAccessOwner(ctx context.Context, ownerType, ownerID, actor string) (bool, error) {
	if ownerType != "ORGANIZATION" || uuid.Validate(ownerID) != nil || actor == "" {
		return false, nil
	}
	result, err := orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*bool, error) {
		allowed, err := s.VisibleTo(tx, root, ownerID, actor)
		return &allowed, err
	})
	if errors.Is(err, organizationDomainEntity.ErrNotFound) {
		return false, nil
	}
	return result != nil && *result, err
}

// VisibleTo can participate in a repository read or write transaction.
func (s Store) VisibleTo(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID, actor string) (bool, error) {
	doc, err := orgstore.Read(tx, root.Collection("organizations").Doc(organizationID))
	if status.Code(err) == codes.NotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return s.organizationVisible(tx, root, organizationID, actor, doc)
}

func (s Store) organizationVisible(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string, doc orgstore.Document) (bool, error) {
	if !doc.Disabled && doc.MembershipMode == "membership" && s.OrganizationMember != nil {
		return s.OrganizationMember(tx, root, id, actor)
	}
	return doc.VisibleLegacyOrganization(actor), nil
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
	if uuid.Validate(id) != nil {
		return "", organizationDomainEntity.ErrInvalid
	}
	visible, err := s.VisibleTo(tx, root, id, actor)
	if !visible || err != nil {
		return "", err
	}
	return id, nil
}

func (s Store) Context(ctx context.Context, user string, preference string, write bool) (*organizationApplicationDto.Context, error) {
	return orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*organizationApplicationDto.Context, error) {
		if write && uuid.Validate(preference) != nil {
			return nil, organizationDomainEntity.ErrInvalid
		}
		orgs := root.Collection("organizations")
		pref := root.Collection("organizationPreferences").Doc(firestorekey.Digest([]byte(user)))
		docs, err := tx.Documents(orgs.WhereEntity(firestore.OrFilter{Filters: []firestore.EntityFilter{
			firestore.PropertyFilter{Path: "ownerUserId", Operator: "==", Value: user},
			firestore.PropertyFilter{Path: "memberUserIds", Operator: "array-contains", Value: user},
		}})).GetAll()
		if err != nil {
			return nil, err
		}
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
		seen := map[string]bool{}
		rows := make([]organizationApplicationDto.VisibleOrganization, 0, len(docs))
		labels := map[string]*string{}
		for _, d := range docs {
			var o orgstore.Document
			if err := d.DataTo(&o); err != nil {
				return nil, err
			}
			if seen[d.Ref.ID] {
				continue
			}
			seen[d.Ref.ID] = true
			visible, err := s.organizationVisible(tx, root, d.Ref.ID, user, o)
			if err != nil {
				return nil, err
			}
			if !visible {
				continue
			}
			row := organizationApplicationDto.VisibleOrganization{ID: d.Ref.ID, Name: o.Name}
			if o.Enterprise != "" {
				label, known := labels[o.Enterprise]
				if !known {
					ent, err := orgstore.Read(tx, root.Collection("enterprises").Doc(o.Enterprise))
					if err != nil && status.Code(err) != codes.NotFound {
						return nil, err
					}
					if err == nil && !ent.Disabled && (ent.MembershipMode == "" || ent.MembershipMode == "legacy" || ent.MembershipMode == "membership") {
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
				return nil, organizationDomainEntity.ErrNotFound
			}
			return &result, tx.Set(pref, map[string]any{"organizationId": selected})
		}
		return &result, nil
	})
}

func (s Store) Create(ctx context.Context, user string, name string) (*organizationDomainEntity.Organization, error) {
	id := uuid.NewString()
	return orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*organizationDomainEntity.Organization, error) {
		return s.createOrganization(tx, root, user, id, strings.TrimSpace(name))
	})
}

func (s Store) createOrganization(tx *firestore.Transaction, root *firestore.DocumentRef, user, id, name string) (*organizationDomainEntity.Organization, error) {
	if name == "" || len([]rune(name)) > 120 {
		return nil, organizationDomainEntity.ErrInvalid
	}
	resource, err := membership.NewResourceRef(root.ID, "organization", id)
	if err != nil {
		return nil, organizationDomainEntity.ErrInvalid
	}
	opening, err := membership.OpenScope(resource, user)
	if err != nil {
		return nil, organizationDomainEntity.ErrInvalid
	}
	org := &organizationDomainEntity.Organization{ID: opening.Resource().ID(), OwnerUserID: opening.OwnerID(), Name: name}
	fields := map[string]any{"createdBy": user, "name": name}
	if s.OpenOrganization != nil {
		if err := s.OpenOrganization(tx, root, id, user); err != nil {
			return nil, err
		}
		fields["membershipMode"] = "membership"
	} else {
		fields["ownerUserId"] = org.OwnerUserID
	}
	return org, tx.Create(root.Collection("organizations").Doc(org.ID), fields)
}

func (s Store) RunOwnershipTransfer(ctx context.Context, organizationID string, transfer func(organizationapp.OwnershipWork) (*organizationDomainEntity.Organization, error)) (*organizationDomainEntity.Organization, error) {
	return orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*organizationDomainEntity.Organization, error) {
		if uuid.Validate(organizationID) != nil || len(organizationID) != 36 {
			return nil, organizationDomainEntity.ErrInvalid
		}
		return transfer(&ownershipWork{store: s, tx: tx, ref: root.Collection("organizations").Doc(organizationID)})
	})
}

type ownershipWork struct {
	store  Store
	formal bool
	tx     *firestore.Transaction
	ref    *firestore.DocumentRef
}

func (w *ownershipWork) Load() (organizationDomainEntity.Organization, []string, bool, error) {
	doc, err := orgstore.Read(w.tx, w.ref)
	if err != nil {
		return organizationDomainEntity.Organization{}, nil, false, err
	}
	org := organizationDomainEntity.Organization{ID: w.ref.ID, Name: doc.Name, OwnerUserID: doc.Owner}
	if doc.MembershipMode == "membership" && !doc.Disabled && w.store.FormalRoster != nil {
		w.formal = true
		root := w.ref.Parent.Parent
		owner, err := w.store.FormalOwner(w.tx, root, w.ref.ID)
		if err != nil || owner == "" {
			return org, nil, false, err
		}
		org.OwnerUserID = owner
		members, err := w.store.FormalRoster(w.tx, root, w.ref.ID)
		return org, members, true, err
	}
	return org, doc.Members, doc.LegacyOrganizationEnabled(), nil
}

func (w ownershipWork) SaveOwner(previous, successor string) error {
	if w.formal {
		return w.tx.Update(ownerState(w.ref.Parent.Parent, w.ref.ID), []firestore.Update{{Path: "ownerUserId", Value: successor}, {Path: "membershipOwnerVersion", Value: firestore.Increment(1)}})
	}
	return w.tx.Update(w.ref, []firestore.Update{
		{Path: "ownerUserId", Value: successor},
		{Path: "memberUserIds", Value: firestore.ArrayUnion(previous)},
		{Path: "membershipOwnerVersion", Value: firestore.Increment(1)},
	})
}

func ownerState(root *firestore.DocumentRef, id string) *firestore.DocumentRef {
	return root.Collection("resourceMembershipStates").Doc(firestorekey.Encode("organization", id))
}

func (s Store) FormalOwner(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (string, error) {
	snap, err := tx.Get(ownerState(root, id))
	if status.Code(err) == codes.NotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var state struct {
		Owner string `firestore:"ownerUserId"`
	}
	if err := snap.DataTo(&state); err != nil {
		return "", err
	}
	if s.OrganizationMember == nil || state.Owner == "" {
		return "", nil
	}
	ok, err := s.OrganizationMember(tx, root, id, state.Owner)
	if !ok {
		return "", err
	}
	return state.Owner, err
}
