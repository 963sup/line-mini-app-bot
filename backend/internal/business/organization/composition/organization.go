// Package composition assembles Organization and its transaction operations.
package composition

import (
	"context"
	"net/http"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/adapter/firestore"
	orghttp "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/adapter/http"
	orgline "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/adapter/line"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/google/uuid"
)

type Dependencies struct {
	EnterpriseScope      func(*firestore.Transaction, *firestore.DocumentRef, string) (enterprise.Scope, error)
	OpenOrganization     func(*firestore.Transaction, *firestore.DocumentRef, string, string) error
	ActiveAccount        func(*firestore.Transaction, string) (bool, error)
	FormalRoster         func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, error)
	ParentIDs            func(*firestore.Transaction, *firestore.DocumentRef, string, string) ([]string, error)
	OrganizationMember   func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	EnterpriseNavigation func(*firestore.Transaction, *firestore.DocumentRef, string) (map[string]string, bool, error)
	CanCreateEnterprise  func(*firestore.Transaction, *firestore.DocumentRef, string) (bool, error)
	CreateEnterprise     func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) error
}

type Organization struct{ store orgdb.Store }

func New(db *firestore.Client, channel string, deps Dependencies) *Organization {
	return &Organization{store: orgdb.Store{
		DB: db, Channel: channel,
		EnterpriseScope: deps.EnterpriseScope, OpenOrganization: deps.OpenOrganization,
		FormalRoster: deps.FormalRoster, ActiveAccount: deps.ActiveAccount, ParentIDs: deps.ParentIDs, OrganizationMember: deps.OrganizationMember,
		EnterpriseNavigation: deps.EnterpriseNavigation, CanCreateEnterprise: deps.CanCreateEnterprise, CreateEnterprise: deps.CreateEnterprise,
	}}
}

func Register(mux *http.ServeMux, auth governancehttp.Authenticator, responses governancehttp.ErrorResponses, entry *Organization) {
	handler := orghttp.Handler{ErrorResponses: responses, Auth: auth}
	if entry != nil {
		handler.Store = entry.store
	}
	httpapi.RegisterOrganizations(mux, handler)
}

func ErrorResponses() governancehttp.ErrorResponses { return orghttp.ErrorResponses() }

func CreationHandler(entry *Organization, appURL string) linetransport.Handler {
	if entry == nil {
		return orgline.CreationHandler(nil, appURL)
	}
	return orgline.CreationHandler(entry.store, appURL)
}

// Create returns the identifier of the newly opened organization.
func (o *Organization) Create(ctx context.Context, actor, name string) (string, error) {
	created, err := o.store.Create(ctx, actor, name, uuid.NewString())
	if err != nil {
		return "", err
	}
	return created.ID, nil
}

func (o *Organization) RepositoryOrganizations(ctx context.Context, actor string) ([]string, error) {
	return o.store.RepositoryOrganizations(ctx, actor)
}

func (o *Organization) FormalOwners(tx *firestore.Transaction, root *firestore.DocumentRef, id string) ([]string, error) {
	return o.store.FormalOwners(tx, root, id)
}

func (o *Organization) BaseRepositoryRole(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string) (auth.RepositoryRole, error) {
	return o.store.BaseRepositoryRole(tx, root, id, actor)
}

func (o *Organization) VisibleTo(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string) (bool, error) {
	return o.store.VisibleTo(tx, root, id, actor)
}

func (o *Organization) EnterpriseAudienceRevision(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string) (int64, error) {
	return o.store.EnterpriseAudienceRevision(tx, root, id, actor)
}

func (o *Organization) EnterpriseAffiliation(tx *firestore.Transaction, root *firestore.DocumentRef, actor, organizationID, enterpriseID string, change *enterprise.AffiliationChange) (*enterprise.OrganizationAffiliation, error) {
	return o.store.EnterpriseAffiliation(tx, root, actor, organizationID, enterpriseID, change)
}

func (o *Organization) EnterpriseOrganizations(tx *firestore.Transaction, root *firestore.DocumentRef, actor, enterpriseID string, admin bool) ([]enterprise.Link, []enterprise.Link, error) {
	return o.store.EnterpriseOrganizations(tx, root, actor, enterpriseID, admin)
}

func MembershipScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (string, bool, error) {
	return orgdb.MembershipScope(tx, root, id)
}

func ResourceScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (organization.Scope, error) {
	return orgdb.ResourceScope(tx, root, id)
}

func (o *Organization) EffectiveOwners(tx *firestore.Transaction, root *firestore.DocumentRef, id string) ([]string, int64, error) {
	return o.store.EffectiveOwners(tx, root, id)
}

func (o *Organization) RemoveDepartingOwner(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor, target string) error {
	return o.store.RemoveDepartingOwner(tx, root, id, actor, target)
}

func (o *Organization) BaseRepositoryGrant(tx *firestore.Transaction, root *firestore.DocumentRef, id, actor string) (auth.RepositoryRole, int64, error) {
	return o.store.BaseRepositoryGrant(tx, root, id, actor)
}
