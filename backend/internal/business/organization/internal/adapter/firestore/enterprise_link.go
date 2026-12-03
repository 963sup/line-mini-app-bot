package organizationdb

import (
	"strconv"

	"cloud.google.com/go/firestore"
	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
	organizationentity "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/domain/entity"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// EnterpriseAudienceRevision checks effective organization membership in the
// repository owner's current enterprise in the caller's transaction.
func (s Store) EnterpriseAudienceRevision(tx *firestore.Transaction, root *firestore.DocumentRef, ownerID, actor string) (int64, error) {
	if s.EnterpriseScope == nil || s.ParentIDs == nil || s.OrganizationMember == nil {
		return 0, nil
	}
	owner, err := ResourceScope(tx, root, ownerID)
	if status.Code(err) == codes.NotFound {
		return 0, nil
	}
	if err != nil || owner.Disabled || owner.EnterpriseLinkRevision < 1 || uuid.Validate(owner.EnterpriseID) != nil {
		return 0, err
	}
	scope, err := s.EnterpriseScope(tx, root, owner.EnterpriseID)
	if status.Code(err) == codes.NotFound {
		return 0, nil
	}
	if err != nil || scope.Disabled {
		return 0, err
	}
	ids, err := s.ParentIDs(tx, root, "organization", actor)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		candidate, err := ResourceScope(tx, root, id)
		if status.Code(err) == codes.NotFound {
			continue
		}
		if err != nil {
			return 0, err
		}
		if candidate.Disabled || candidate.EnterpriseLinkRevision < 1 || candidate.EnterpriseID != owner.EnterpriseID {
			continue
		}
		member, err := s.OrganizationMember(tx, root, id, actor)
		if err != nil {
			return 0, err
		}
		if member {
			return owner.EnterpriseLinkRevision, nil
		}
	}
	return 0, nil
}

// EnterpriseAffiliation participates in the enterprise owner's transaction.
func (s Store) EnterpriseAffiliation(tx *firestore.Transaction, root *firestore.DocumentRef, actor, organizationID, enterpriseID string, change *enterprisedto.AffiliationChange) (*enterprisedto.OrganizationAffiliation, error) {
	ref := root.Collection("organizations").Doc(organizationID)
	doc, err := firestoretx.Read[organizationDocument](tx, ref)
	if err != nil {
		return nil, err
	}
	owners, err := s.FormalOwners(tx, root, organizationID)
	if err != nil {
		return nil, err
	}
	resource := organizationentity.Organization{EnterpriseID: doc.Enterprise, Disabled: doc.Disabled}
	if err := resource.CheckAffiliationOwner(actor, owners, enterpriseID); err != nil {
		return nil, err
	}
	state := &enterprisedto.OrganizationAffiliation{Attached: doc.Enterprise == enterpriseID, Revision: doc.EnterpriseLinkRevision}
	if state.Revision < 0 || (state.Attached && state.Revision == 0) {
		return nil, organization.ErrConflict
	}
	if change == nil {
		return state, nil
	}
	if change.ExpectedRevision < 0 || change.ExpectedRevision >= 1<<53-1 {
		return nil, organization.ErrInvalid
	}
	changes := ref.Collection("enterpriseLinkChanges")
	if change.ExpectedRevision != state.Revision {
		if change.ExpectedRevision+1 == state.Revision && state.Attached == change.Attached {
			row, err := tx.Get(changes.Doc(strconv.FormatInt(state.Revision, 10)))
			if err != nil {
				return nil, err
			}
			data := row.Data()
			if data["actorUserId"] == actor && data["targetEnterpriseId"] == enterpriseID {
				return state, nil
			}
		}
		return nil, organization.ErrConflict
	}
	if state.Attached == change.Attached {
		return state, nil
	}
	nextEnterprise, action := "", "enterprise_detached"
	if change.Attached {
		nextEnterprise, action = enterpriseID, "enterprise_attached"
	}
	state.Revision++
	state.Attached = change.Attached
	if err := tx.Update(ref, []firestore.Update{
		{Path: "enterpriseId", Value: nextEnterprise},
		{Path: "enterpriseLinkRevision", Value: state.Revision},
	}); err != nil {
		return nil, err
	}
	return state, tx.Create(changes.Doc(strconv.FormatInt(state.Revision, 10)), map[string]any{
		"action": action, "actorUserId": actor, "organizationId": organizationID, "targetEnterpriseId": enterpriseID,
		"previousEnterpriseId": doc.Enterprise, "enterpriseId": nextEnterprise,
		"revision": state.Revision, "at": firestore.ServerTimestamp,
	})
}

func (s Store) EnterpriseOrganizations(tx *firestore.Transaction, root *firestore.DocumentRef, actor, enterpriseID string, admin bool) ([]enterprisedto.Link, []enterprisedto.Link, error) {
	var visible, assignable []enterprisedto.Link
	docs, e := tx.Documents(root.Collection("organizations").Where("enterpriseId", "==", enterpriseID)).GetAll()
	if e != nil {
		return nil, nil, e
	}
	for _, d := range docs {
		var org organizationDocument
		if e := d.DataTo(&org); e != nil {
			return nil, nil, e
		}
		canView := admin
		if !canView {
			canView, e = s.organizationVisible(tx, root, d.Ref.ID, actor, org)
			if e != nil {
				return nil, nil, e
			}
		}
		if admin && !org.Disabled {
			assignable = append(assignable, enterprisedto.Link{ID: d.Ref.ID, Name: org.Name})
		}
		if canView {
			visible = append(visible, enterprisedto.Link{ID: d.Ref.ID, Name: org.Name})
		}
	}

	return visible, assignable, nil
}
