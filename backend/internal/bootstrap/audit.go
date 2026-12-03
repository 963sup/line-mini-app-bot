package bootstrap

import (
	"net/http"

	"cloud.google.com/go/firestore"
	auditcomposition "github.com/963sup/line-mini-app-bot/internal/business/audit/composition"
	identity "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	membership "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	organization "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	repository "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
)

func registerAudit(mux *http.ServeMux, auth auditcomposition.Authenticator, db *firestore.Client, channel string, org *organization.Organization, members *membership.Membership) {
	access := auditcomposition.Access{Affiliations: organization.AuditAffiliations, Repositories: repository.OrganizationAuditRepositories}
	if db != nil && org != nil && members != nil {
		access.Owners = auditcomposition.OwnerReaders{
			OrganizationOwners: org.FormalOwners,
			ActiveAccount:      identity.ActiveAccountLookup(db),
			EnterpriseRole:     members.EnterpriseRole,
		}
	}
	auditcomposition.Register(mux, auth, db, channel, access)
}
