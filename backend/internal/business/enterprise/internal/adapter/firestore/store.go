package enterprisedb

import (
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/application/port"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
)

import (
	"context"
	"errors"
	"strings"

	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/application/command"
	enterprise "github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/domain"

	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/domain/policy"

	"cloud.google.com/go/firestore"
	enterprisecontract "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/application/dto"

	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type enterpriseDocument struct {
	Name              string `firestore:"name"`
	Disabled          bool   `firestore:"disabled"`
	MembershipVersion int64  `firestore:"membershipVersion"`
}

type Store struct {
	WriteRole      func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) error
	OtherOwner     func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	Role           func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
	ParentIDs      func(*firestore.Transaction, *firestore.DocumentRef, string, string) ([]string, error)
	OpenEnterprise func(*firestore.Transaction, *firestore.DocumentRef, string, string) error
	DB             *firestore.Client
	Channel        string
	Affiliation    func(tx *firestore.Transaction, root *firestore.DocumentRef, actor, organizationID, enterpriseID string, change *enterprisecontract.AffiliationChange) (*enterprisecontract.OrganizationAffiliation, error)
	Organizations  func(*firestore.Transaction, *firestore.DocumentRef, string, string, bool) ([]enterprisecontract.Link, []enterprisecontract.Link, error)
	Teams          func(*firestore.Transaction, *firestore.DocumentRef, string, string, bool, []enterprisecontract.Link) ([]enterprisecontract.Link, error)
}

type grant struct {
	Enabled      bool   `firestore:"enabled"`
	EnterpriseID string `firestore:"enterpriseId"`
}

func Provisioning(tx *firestore.Transaction, root *firestore.DocumentRef, user string) (grant, *firestore.DocumentRef, error) {
	ref := root.Collection("enterpriseEntitlements").Doc(firestorekey.Digest([]byte(user)))
	d, e := tx.Get(ref)
	var g grant
	if status.Code(e) == codes.NotFound {
		return g, ref, nil
	}
	if e == nil {
		e = d.DataTo(&g)
	}
	return g, ref, e
}

// CanStartCreation checks the same provisioning decision used by creation.
func CanStartCreation(tx *firestore.Transaction, root *firestore.DocumentRef, actor string) (bool, error) {
	g, _, err := Provisioning(tx, root, actor)
	return policy.CanProvision(g.Enabled, g.EnterpriseID, false), err
}

// CreateFromConversation joins the caller's conversation transaction.
func (s Store) CreateFromConversation(tx *firestore.Transaction, root *firestore.DocumentRef, actor, id, name string) error {
	_, err := s.CreateInTransaction(tx, root, actor, id, name, false)
	return err
}

// NavigationFacts supplies Enterprise-owned visibility and provisioning facts
// from the transaction used by the organization navigation query.
func (s Store) NavigationFacts(tx *firestore.Transaction, root *firestore.DocumentRef, user string) (map[string]string, bool, error) {
	canCreate, err := CanStartCreation(tx, root, user)
	if err != nil {
		return nil, false, err
	}
	labels := map[string]string{}
	if s.ParentIDs != nil {
		ids, err := s.ParentIDs(tx, root, "enterprise", user)
		if err != nil {
			return nil, false, err
		}
		for _, id := range ids {
			ent, err := firestoretx.Read[enterpriseDocument](tx, root.Collection("enterprises").Doc(id))
			if status.Code(err) == codes.NotFound {
				continue
			}
			if err != nil {
				return nil, false, err
			}
			if !ent.Disabled {
				labels[id] = ent.Name
			}
		}
	}
	return labels, canCreate, nil
}

func (s Store) CreateEnterprise(ctx context.Context, user, name string) (*enterprisecontract.Link, error) {
	id := uuid.NewString()
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, enterprise.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*enterprisecontract.Link, error) {
		return s.CreateInTransaction(tx, root, user, id, strings.TrimSpace(name), true)
	})
}

func (s Store) CreateInTransaction(tx *firestore.Transaction, root *firestore.DocumentRef, user, id, name string, allowExisting bool) (*enterprisecontract.Link, error) {
	if name == "" || len([]rune(name)) > 120 {
		return nil, enterprise.ErrInvalid
	}
	g, ref, e := Provisioning(tx, root, user)
	if e != nil {
		return nil, e
	}
	if !policy.CanProvision(g.Enabled, g.EnterpriseID, allowExisting) {
		return nil, enterprisecontract.ErrProvisioningForbidden
	}
	if g.EnterpriseID != "" {
		existing, e := firestoretx.Read[enterpriseDocument](tx, root.Collection("enterprises").Doc(g.EnterpriseID))
		if e != nil {
			return nil, e
		}
		role, err := s.actorRole(tx, root, g.EnterpriseID, user, existing)
		if err != nil {
			return nil, err
		}
		if role != "owner" {
			return nil, enterprisecontract.ErrProvisioningForbidden
		}
		return &enterprisecontract.Link{ID: g.EnterpriseID, Name: existing.Name}, nil
	}
	fields := map[string]any{"name": name, "createdBy": user}
	if s.OpenEnterprise == nil {
		return nil, errors.New("enterprise membership unavailable")
	}
	if err := s.OpenEnterprise(tx, root, id, user); err != nil {
		return nil, err
	}
	if e := tx.Create(root.Collection("enterprises").Doc(id), fields); e != nil {
		return nil, e
	}
	return &enterprisecontract.Link{ID: id, Name: name}, tx.Update(ref, []firestore.Update{{Path: "enterpriseId", Value: id}})
}

func (s Store) actorRole(tx *firestore.Transaction, root *firestore.DocumentRef, id, user string, ent enterpriseDocument) (string, error) {
	if user == "" || ent.Disabled {
		return "", nil
	}
	if s.Role == nil {
		return "", errors.New("enterprise membership unavailable")
	}
	return s.Role(tx, root, id, user)
}

func (s Store) Enterprise(ctx context.Context, user, id string) (*enterprisedto.Detail, error) {
	if uuid.Validate(id) != nil {
		return nil, enterprise.ErrInvalid
	}
	if s.Organizations == nil || s.Teams == nil {
		return nil, errors.New("enterprise directory unavailable")
	}
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, enterprise.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*enterprisedto.Detail, error) {
		ent, e := firestoretx.Read[enterpriseDocument](tx, root.Collection("enterprises").Doc(id))
		if e != nil {
			return nil, e
		}
		if ent.Disabled {
			return nil, enterprise.ErrNotFound
		}
		role, e := s.actorRole(tx, root, id, user, ent)
		if e != nil {
			return nil, e
		}
		owner := role == "owner"
		admin := owner || role == "manager"
		view := enterprisedto.Detail{ID: id, Name: ent.Name, CanManage: owner, CanManageTeams: admin, Organizations: []enterprisecontract.Link{}, Teams: []enterprisecontract.Link{}}
		if owner {
			view.MembershipVersion = &ent.MembershipVersion
		}
		view.Organizations, view.AssignableOrganizations, e = s.Organizations(tx, root, user, id, admin)
		if e != nil {
			return nil, e
		}
		if role == "" && len(view.Organizations) == 0 {
			return nil, enterprise.ErrNotFound
		}
		teams, err := s.Teams(tx, root, user, id, admin, view.Organizations)
		if err != nil {
			return nil, err
		}
		view.Teams = append(view.Teams, teams...)
		return &view, nil
	})
}

func (s Store) RunOrganizationLink(ctx context.Context, id, organization string, apply func(port.OrganizationLink) (*enterprisecontract.OrganizationAffiliation, error)) (*enterprisecontract.OrganizationAffiliation, error) {
	if uuid.Validate(id) != nil || uuid.Validate(organization) != nil {
		return nil, enterprise.ErrInvalid
	}
	return firestoretx.RunChannel(ctx, s.DB, s.Channel, enterprise.ErrNotFound, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*enterprisecontract.OrganizationAffiliation, error) {
		return apply(organizationLink{
			enterpriseWork: enterpriseWork{store: s, tx: tx, ref: root.Collection("enterprises").Doc(id)},
			affiliation: func(actor string, change *enterprisecontract.AffiliationChange) (*enterprisecontract.OrganizationAffiliation, error) {
				if s.Affiliation == nil {
					return nil, errors.New("organization attachment unavailable")
				}
				return s.Affiliation(tx, root, actor, organization, id, change)
			},
		})
	})
}

type enterpriseWork struct {
	store Store
	tx    *firestore.Transaction
	ref   *firestore.DocumentRef
}

func (w enterpriseWork) Enterprise(actor string) (port.EnterpriseFacts, error) {
	ent, err := firestoretx.Read[enterpriseDocument](w.tx, w.ref)
	if err != nil {
		return port.EnterpriseFacts{}, err
	}
	role, err := w.store.actorRole(w.tx, w.ref.Parent.Parent, w.ref.ID, actor, ent)
	return port.EnterpriseFacts{Active: !ent.Disabled, ActorIsOwner: role == "owner"}, err
}

type organizationLink struct {
	enterpriseWork
	affiliation func(actor string, change *enterprisecontract.AffiliationChange) (*enterprisecontract.OrganizationAffiliation, error)
}

func (w organizationLink) AffiliationForOwner(actor string, change *enterprisecontract.AffiliationChange) (*enterprisecontract.OrganizationAffiliation, error) {
	return w.affiliation(actor, change)
}

func (s Store) SetMemberRole(ctx context.Context, c command.MemberChange) error {
	if !c.Valid() || !identity.ValidUserID(c.Target) || uuid.Validate(c.EnterpriseID) != nil {
		return enterprise.ErrInvalid
	}
	if s.Role == nil || s.WriteRole == nil || s.OtherOwner == nil {
		return enterprise.ErrNotFound
	}
	root := s.DB.Collection("channels").Doc(s.Channel)
	ref := root.Collection("enterprises").Doc(c.EnterpriseID)
	var denied bool
	err := s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		denied = false
		ent, err := firestoretx.Read[enterpriseDocument](tx, ref)
		if status.Code(err) == codes.NotFound {
			return enterprise.ErrNotFound
		}
		if err != nil {
			return err
		}
		if ent.Disabled {
			return enterprise.ErrNotFound
		}
		role, err := s.Role(tx, root, c.EnterpriseID, c.Actor)
		if err != nil {
			return err
		}
		if role != "owner" {
			denied = true
			rejection := ref.Collection("governanceDenials").Doc(firestorekey.Encode(c.Actor, c.RequestID, "set_enterprise_member_role"))
			if _, err := tx.Get(rejection); err == nil {
				return nil
			} else if status.Code(err) != codes.NotFound {
				return err
			}
			return tx.Create(rejection, map[string]any{"actorUserId": c.Actor, "action": "set_enterprise_member_role", "requestId": c.RequestID, "at": firestore.ServerTimestamp})
		}
		receipt := root.Collection("membershipAudits").Doc(firestorekey.Encode("enterprise_role", c.EnterpriseID, c.Actor, c.RequestID))
		fingerprint := firestorekey.JSONDigest(c)
		prior, err := tx.Get(receipt)
		if err == nil {
			value, err := prior.DataAt("fingerprint")
			if err != nil {
				return err
			}
			if value != fingerprint {
				return enterprise.ErrMembershipConflict
			}
			return nil
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		if c.ExpectedVersion != ent.MembershipVersion {
			return enterprise.ErrMembershipConflict
		}
		if c.Actor == c.Target && c.Role != "owner" {
			other, err := s.OtherOwner(tx, root, c.EnterpriseID, c.Target)
			if err != nil {
				return err
			}
			if !other {
				return enterprise.ErrLastOwner
			}
		}
		if err := s.WriteRole(tx, root, c.EnterpriseID, c.Target, c.Role); err != nil {
			return err
		}
		if err := tx.Update(ref, []firestore.Update{{Path: "membershipVersion", Value: firestore.Increment(1)}}); err != nil {
			return err
		}
		return tx.Create(receipt, map[string]any{"resourceType": "enterprise", "resourceId": c.EnterpriseID, "actorUserId": c.Actor, "targetUserId": c.Target, "action": "set_enterprise_member_role", "requestId": c.RequestID, "role": c.Role, "fingerprint": fingerprint, "version": ent.MembershipVersion + 1, "at": firestore.ServerTimestamp})
	})
	if err == nil && denied {
		return enterprise.ErrNotFound
	}
	return err
}

// MembershipScope reads the resource facts used for qualification in the caller's transaction.
func MembershipScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (disabled bool, err error) {
	scope, err := ResourceScope(tx, root, id)
	return scope.Disabled, err
}

func ResourceScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (enterprisecontract.Scope, error) {
	var row struct {
		PrivateProjectsOnly bool   `firestore:"privateProjectsOnly"`
		Name                string `firestore:"name"`
		Disabled            bool   `firestore:"disabled"`
	}
	doc, err := tx.Get(root.Collection("enterprises").Doc(id))
	if err != nil {
		return enterprisecontract.Scope{}, err
	}
	if err := doc.DataTo(&row); err != nil {
		return enterprisecontract.Scope{}, err
	}
	return enterprisecontract.Scope{Name: row.Name, Disabled: row.Disabled, PrivateProjectsOnly: row.PrivateProjectsOnly}, nil
}
