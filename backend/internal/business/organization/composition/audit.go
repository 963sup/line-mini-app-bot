package composition

import (
	"time"

	"cloud.google.com/go/firestore"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/adapter/firestore"
)

func AuditAffiliations(tx *firestore.Transaction, root *firestore.DocumentRef, enterpriseID string) (map[string]time.Time, error) {
	return orgdb.AuditAffiliations(tx, root, enterpriseID)
}
