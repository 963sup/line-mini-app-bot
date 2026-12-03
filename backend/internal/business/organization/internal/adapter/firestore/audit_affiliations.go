package organizationdb

import (
	"strconv"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// AuditAffiliations returns the inclusive commit watermark of each current
// attachment. Reattaching the same enterprise starts a new interval.
func AuditAffiliations(tx *firestore.Transaction, root *firestore.DocumentRef, enterpriseID string) (map[string]time.Time, error) {
	docs, err := tx.Documents(root.Collection("organizations").Where("enterpriseId", "==", enterpriseID)).GetAll()
	if err != nil {
		return nil, err
	}
	result := make(map[string]time.Time, len(docs))
	for _, doc := range docs {
		var org organizationDocument
		if err := doc.DataTo(&org); err != nil {
			return nil, err
		}
		if org.Disabled || org.EnterpriseLinkRevision < 1 {
			continue
		}
		change, err := tx.Get(doc.Ref.Collection("enterpriseLinkChanges").Doc(strconv.FormatInt(org.EnterpriseLinkRevision, 10)))
		if status.Code(err) == codes.NotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		values := change.Data()
		if values["action"] == "enterprise_attached" && values["organizationId"] == doc.Ref.ID && values["enterpriseId"] == enterpriseID && values["revision"] == org.EnterpriseLinkRevision {
			result[doc.Ref.ID] = change.CreateTime
		}
	}
	return result, nil
}
