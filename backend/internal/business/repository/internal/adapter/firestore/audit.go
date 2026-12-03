package firestore

import (
	"cloud.google.com/go/firestore"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

// OrganizationAuditRepositories supplies the current repository scope in the audit transaction.
func OrganizationAuditRepositories(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID string) ([]*firestore.DocumentRef, error) {
	rows, err := tx.Documents(root.Collection("repositories").Where("ownerId", "==", organizationID).Select("ownerType")).GetAll()
	if err != nil {
		return nil, err
	}
	var refs []*firestore.DocumentRef
	for _, row := range rows {
		if row.Data()["ownerType"] == string(repositoryentity.OwnerOrganization) {
			refs = append(refs, row.Ref)
		}
	}
	return refs, nil
}
