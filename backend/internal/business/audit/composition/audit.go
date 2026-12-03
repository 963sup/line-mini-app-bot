// Package composition connects Audit Log to the HTTP transport and current owner checks.
package composition

import (
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	auditdb "github.com/963sup/line-mini-app-bot/internal/business/audit/internal/adapter/firestore"
	audithttp "github.com/963sup/line-mini-app-bot/internal/business/audit/internal/adapter/http"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
)

type Authenticator = governancehttp.Authenticator
type OwnerReaders = auditdb.OwnerReaders

type Access struct {
	Owners       OwnerReaders
	Affiliations func(*firestore.Transaction, *firestore.DocumentRef, string) (map[string]time.Time, error)
	Repositories func(*firestore.Transaction, *firestore.DocumentRef, string) ([]*firestore.DocumentRef, error)
}

func Register(mux *http.ServeMux, auth Authenticator, db *firestore.Client, channel string, access Access) {
	handler := audithttp.Handler{Auth: auth}
	if db != nil && access.Owners.OrganizationOwners != nil && access.Owners.ActiveAccount != nil &&
		access.Owners.EnterpriseRole != nil && access.Repositories != nil {
		handler.Store = auditdb.Store{DB: db, Channel: channel, Authorize: access.Owners.Allows, Affiliations: access.Affiliations, Repositories: access.Repositories}
	}
	httpapi.RegisterAudit(mux, handler)
}
