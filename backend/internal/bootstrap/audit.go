package bootstrap

import (
	"net/http"
	"slices"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/audit"
	auditcomposition "github.com/963sup/line-mini-app-bot/internal/business/audit/composition"
	identity "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	membership "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	organization "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	repository "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
)

func registerAudit(mux *http.ServeMux, auth auditcomposition.Authenticator, db *firestore.Client, channel string, org *organization.Organization, members *membership.Membership) {
	access := auditcomposition.Access{Affiliations: organization.AuditAffiliations, Repositories: repository.OrganizationAuditRepositories}
	if db != nil && org != nil && members != nil {
		active := identity.ActiveAccountLookup(db)
		access.Owner = func(tx *firestore.Transaction, root *firestore.DocumentRef, scope audit.Scope, actor string) (bool, error) {
			if scope.Kind == "organization" {
				owners, err := org.FormalOwners(tx, root, scope.ID)
				return slices.Contains(owners, actor), err
			}
			ok, err := active(tx, actor)
			if err != nil || !ok {
				return false, err
			}
			role, err := members.EnterpriseRole(tx, root, scope.ID, actor)
			return role == "owner", err
		}
	}
	auditcomposition.Register(mux, auth, db, channel, access)
}
