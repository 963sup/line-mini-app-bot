package enterprisedb

import (
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/port"
	organizationDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
)

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/command"
	enterprise "github.com/963sup/line-mini-app-bot/internal/business/enterprise/domain"
	"slices"
	"strings"

	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/domain/policy"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/dto"

	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/firestore"
	groupport "github.com/963sup/line-mini-app-bot/internal/business/team/application/port"
	groupentity "github.com/963sup/line-mini-app-bot/internal/business/team/domain/entity"

	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Store struct {
	WriteRole      func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) error
	OtherOwner     func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	Role           func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
	ParentIDs      func(*firestore.Transaction, *firestore.DocumentRef, string, string) ([]string, error)
	OpenEnterprise func(*firestore.Transaction, *firestore.DocumentRef, string, string) error
	GrantOwner     func(*firestore.Transaction, *firestore.DocumentRef, string, string) error
	DB             *firestore.Client
	Channel        string
	Groups         interface {
		Get(context.Context, string, string) (groupentity.Group, error)
	}
	AttachOrganization func(tx *firestore.Transaction, root *firestore.DocumentRef, actor, organizationID, enterpriseID string) error
	Organizations      func(*firestore.Transaction, *firestore.DocumentRef, string, string, bool) ([]dto.Link, []dto.Link, error)
	Teams              func(*firestore.Transaction, *firestore.DocumentRef, string, string, bool, []dto.Link) ([]dto.TeamCandidate, error)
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
	// Keep the array-contains queries separate for Firestore compatibility.
	for _, q := range []firestore.Query{
		root.Collection("enterprises").Where("ownerUserId", "==", user),
		root.Collection("enterprises").Where("ownerUserIds", "array-contains", user),
		root.Collection("enterprises").Where("managerUserIds", "array-contains", user),
	} {
		docs, err := tx.Documents(q).GetAll()
		if err != nil {
			return nil, false, err
		}
		for _, doc := range docs {
			var ent orgstore.Document
			if err := doc.DataTo(&ent); err != nil {
				return nil, false, err
			}
			if legacyEnterpriseEnabled(ent) {
				labels[doc.Ref.ID] = ent.Name
			}
		}
	}
	if s.ParentIDs != nil {
		ids, err := s.ParentIDs(tx, root, "enterprise", user)
		if err != nil {
			return nil, false, err
		}
		for _, id := range ids {
			ent, err := orgstore.Read(tx, root.Collection("enterprises").Doc(id))
			if status.Code(err) == codes.NotFound {
				continue
			}
			if err != nil {
				return nil, false, err
			}
			if !ent.Disabled && ent.MembershipMode == "membership" {
				labels[id] = ent.Name
			}
		}
	}
	return labels, canCreate, nil
}

func (s Store) CreateEnterprise(ctx context.Context, user, name string) (*dto.Link, error) {
	id := uuid.NewString()
	return orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*dto.Link, error) {
		return s.CreateInTransaction(tx, root, user, id, strings.TrimSpace(name), true)
	})
}

func (s Store) CreateInTransaction(tx *firestore.Transaction, root *firestore.DocumentRef, user, id, name string, allowExisting bool) (*dto.Link, error) {
	if name == "" || len([]rune(name)) > 120 {
		return nil, organizationDomainEntity.ErrInvalid
	}
	g, ref, e := Provisioning(tx, root, user)
	if e != nil {
		return nil, e
	}
	if !policy.CanProvision(g.Enabled, g.EnterpriseID, allowExisting) {
		return nil, organizationDomainEntity.ErrForbidden
	}
	if g.EnterpriseID != "" {
		existing, e := orgstore.Read(tx, root.Collection("enterprises").Doc(g.EnterpriseID))
		if e != nil {
			return nil, e
		}
		role, err := s.actorRole(tx, root, g.EnterpriseID, user, existing)
		if err != nil {
			return nil, err
		}
		if role != "owner" {
			return nil, organizationDomainEntity.ErrForbidden
		}
		return &dto.Link{ID: g.EnterpriseID, Name: existing.Name}, nil
	}
	fields := map[string]any{"name": name, "createdBy": user}
	if s.OpenEnterprise != nil {
		if err := s.OpenEnterprise(tx, root, id, user); err != nil {
			return nil, err
		}
		fields["membershipMode"] = "membership"
	} else {
		fields["ownerUserIds"] = []string{user}
	}
	if e := tx.Create(root.Collection("enterprises").Doc(id), fields); e != nil {
		return nil, e
	}
	return &dto.Link{ID: id, Name: name}, tx.Update(ref, []firestore.Update{{Path: "enterpriseId", Value: id}})
}

func legacyEnterpriseEnabled(ent orgstore.Document) bool {
	return !ent.Disabled && (ent.MembershipMode == "" || ent.MembershipMode == "legacy")
}

func (s Store) actorRole(tx *firestore.Transaction, root *firestore.DocumentRef, id, user string, ent orgstore.Document) (string, error) {
	if user == "" || ent.Disabled {
		return "", nil
	}
	if ent.MembershipMode == "membership" && s.Role != nil {
		return s.Role(tx, root, id, user)
	}
	if legacyEnterpriseEnabled(ent) {
		if ent.IsOwner(user) {
			return "owner", nil
		}
		if slices.Contains(ent.Managers, user) {
			return "manager", nil
		}
	}
	return "", nil
}

func (s Store) Enterprise(ctx context.Context, user, id string) (*dto.Detail, error) {
	if uuid.Validate(id) != nil {
		return nil, organizationDomainEntity.ErrInvalid
	}
	if s.Organizations == nil || s.Teams == nil {
		return nil, errors.New("enterprise directory unavailable")
	}
	type snapshot struct {
		detail     dto.Detail
		candidates []dto.TeamCandidate
	}
	data, err := orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*snapshot, error) {
		ent, e := orgstore.Read(tx, root.Collection("enterprises").Doc(id))
		if e != nil {
			return nil, e
		}
		if ent.Disabled || (ent.MembershipMode != "" && ent.MembershipMode != "legacy" && ent.MembershipMode != "membership") {
			return nil, organizationDomainEntity.ErrNotFound
		}
		role, e := s.actorRole(tx, root, id, user, ent)
		if e != nil {
			return nil, e
		}
		owner := role == "owner"
		admin := owner || role == "manager"
		view := dto.Detail{ID: id, Name: ent.Name, CanManage: owner, CanManageTeams: admin, Organizations: []dto.Link{}, Teams: []dto.Link{}}
		if owner && ent.MembershipMode == "membership" {
			view.MembershipVersion = &ent.MembershipVersion
		}
		view.Organizations, view.AssignableOrganizations, e = s.Organizations(tx, root, user, id, admin)
		if e != nil {
			return nil, e
		}
		if role == "" && len(view.Organizations) == 0 {
			return nil, organizationDomainEntity.ErrNotFound
		}
		teams, err := s.Teams(tx, root, user, id, admin, view.Organizations)
		if err != nil {
			return nil, err
		}
		return &snapshot{view, teams}, nil
	})
	if err != nil {
		return nil, err
	}
	for _, candidate := range data.candidates {
		if candidate.CheckLINE {
			if s.Groups == nil {
				return nil, groupport.ErrUnavailable
			}
			_, err := s.Groups.Get(ctx, user, candidate.ID)
			if errors.Is(err, groupentity.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
		}
		data.detail.Teams = append(data.detail.Teams, candidate.Link)
	}
	return &data.detail, nil
}

func (s Store) RunOwnerChange(ctx context.Context, id, owner string, apply func(port.OwnerChange) (*dto.Link, error)) (*dto.Link, error) {
	if uuid.Validate(id) != nil || !lineid.ValidUser(owner) {
		return nil, organizationDomainEntity.ErrInvalid
	}
	return orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*dto.Link, error) {
		return apply(ownerChange{enterpriseWork{store: s, tx: tx, ref: root.Collection("enterprises").Doc(id)}, owner})
	})
}

func (s Store) RunOrganizationLink(ctx context.Context, id, organization string, apply func(port.OrganizationLink) (*dto.Link, error)) (*dto.Link, error) {
	if uuid.Validate(id) != nil || uuid.Validate(organization) != nil {
		return nil, organizationDomainEntity.ErrInvalid
	}
	return orgstore.Run(ctx, s.DB, s.Channel, func(tx *firestore.Transaction, root *firestore.DocumentRef) (*dto.Link, error) {
		return apply(organizationLink{
			enterpriseWork: enterpriseWork{store: s, tx: tx, ref: root.Collection("enterprises").Doc(id)},
			attach: func(actor string) error {
				if s.AttachOrganization == nil {
					return errors.New("organization attachment unavailable")
				}
				return s.AttachOrganization(tx, root, actor, organization, id)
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
	ent, err := orgstore.Read(w.tx, w.ref)
	if err != nil {
		return port.EnterpriseFacts{}, err
	}
	role, err := w.store.actorRole(w.tx, w.ref.Parent.Parent, w.ref.ID, actor, ent)
	return port.EnterpriseFacts{Name: ent.Name, Active: legacyEnterpriseEnabled(ent) || (!ent.Disabled && ent.MembershipMode == "membership"), ActorIsOwner: role == "owner"}, err
}

type ownerChange struct {
	enterpriseWork
	owner string
}

func (w ownerChange) AddOwner() error {
	ent, err := orgstore.Read(w.tx, w.ref)
	if err != nil {
		return err
	}
	if ent.MembershipMode == "membership" {
		if w.store.GrantOwner == nil {
			return errors.New("membership writer unavailable")
		}
		role, err := w.store.actorRole(w.tx, w.ref.Parent.Parent, w.ref.ID, w.owner, ent)
		if err != nil || role == "owner" {
			return err
		}
		// The compatibility request has no version or request ID. A former
		// owner can only be regranted through the versioned membership command.
		_, err = w.tx.Get(formerOwner(w.ref, w.owner))
		if err == nil {
			return enterprise.ErrMembershipConflict
		}
		if status.Code(err) != codes.NotFound {
			return err
		}
		if err := w.store.GrantOwner(w.tx, w.ref.Parent.Parent, w.ref.ID, w.owner); err != nil {
			return err
		}
		return w.tx.Update(w.ref, []firestore.Update{{Path: "membershipVersion", Value: firestore.Increment(1)}})
	}
	return w.tx.Update(w.ref, []firestore.Update{{Path: "ownerUserIds", Value: firestore.ArrayUnion(w.owner)}})
}

type organizationLink struct {
	enterpriseWork
	attach func(actor string) error
}

func (w organizationLink) AttachForOwner(actor string) error { return w.attach(actor) }

func (s Store) SetMemberRole(ctx context.Context, c command.MemberChange) error {
	if !c.Valid() || !lineid.ValidUser(c.Target) || uuid.Validate(c.EnterpriseID) != nil {
		return organizationDomainEntity.ErrInvalid
	}
	if s.Role == nil || s.WriteRole == nil || s.OtherOwner == nil {
		return enterprise.ErrNotFound
	}
	root := s.DB.Collection("channels").Doc(s.Channel)
	ref := root.Collection("enterprises").Doc(c.EnterpriseID)
	return s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		ent, err := orgstore.Read(tx, ref)
		if status.Code(err) == codes.NotFound {
			return enterprise.ErrNotFound
		}
		if err != nil {
			return err
		}
		if ent.MembershipMode != "membership" || ent.Disabled {
			return enterprise.ErrNotFound
		}
		role, err := s.Role(tx, root, c.EnterpriseID, c.Actor)
		if err != nil {
			return err
		}
		if role != "owner" {
			return enterprise.ErrNotFound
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
		var demotingOwner bool
		if c.Role != "owner" {
			current, err := s.Role(tx, root, c.EnterpriseID, c.Target)
			if err != nil {
				return err
			}
			demotingOwner = current == "owner"
		}
		if err := s.WriteRole(tx, root, c.EnterpriseID, c.Target, c.Role); err != nil {
			return err
		}
		if demotingOwner {
			if err := tx.Set(formerOwner(ref, c.Target), map[string]any{"membershipVersion": ent.MembershipVersion + 1}); err != nil {
				return err
			}
		}
		if err := tx.Update(ref, []firestore.Update{{Path: "membershipVersion", Value: firestore.Increment(1)}}); err != nil {
			return err
		}
		return tx.Create(receipt, map[string]any{"resourceType": "enterprise", "resourceId": c.EnterpriseID, "actorUserId": c.Actor, "targetUserId": c.Target, "action": "set_enterprise_member_role", "role": c.Role, "fingerprint": fingerprint, "version": ent.MembershipVersion + 1, "at": firestore.ServerTimestamp})
	})
}

func formerOwner(enterprise *firestore.DocumentRef, user string) *firestore.DocumentRef {
	return enterprise.Collection("formerOwners").Doc(firestorekey.Digest([]byte(user)))
}
