package organizationdb

import (
	"cloud.google.com/go/firestore"
	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/dto"
	organizationentity "github.com/963sup/line-mini-app-bot/internal/business/organization/domain/entity"
	firestoretx "github.com/963sup/line-mini-app-bot/internal/platform/firestore"
)

// AttachEnterprise joins the enterprise owner's transaction.
func (s Store) AttachEnterprise(tx *firestore.Transaction, root *firestore.DocumentRef, actor, organizationID, enterpriseID string) error {
	ref := root.Collection("organizations").Doc(organizationID)
	doc, err := firestoretx.Read[organizationDocument](tx, ref)
	if err != nil {
		return err
	}
	resource := organizationentity.Organization{EnterpriseID: doc.Enterprise, Disabled: doc.Disabled}
	owner, err := s.FormalOwner(tx, root, organizationID)
	if err != nil {
		return err
	}
	org, err := resource.AttachForOwner(actor, owner, enterpriseID)
	if err != nil || doc.Enterprise == org.EnterpriseID {
		return err
	}
	return tx.Update(ref, []firestore.Update{{Path: "enterpriseId", Value: org.EnterpriseID}})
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
