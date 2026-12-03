// Package composition assembles Enterprise for Bootstrap and integration tests.
package composition

import (
	"net/http"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	enterprisedb "github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/adapter/firestore"
	enterprisehttp "github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/adapter/http"
	"github.com/963sup/line-mini-app-bot/internal/business/internal/adapter/governancehttp"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
)

type Membership struct {
	WriteRole  func(*firestore.Transaction, *firestore.DocumentRef, string, string, string) error
	OtherOwner func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	Role       func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
	ParentIDs  func(*firestore.Transaction, *firestore.DocumentRef, string, string) ([]string, error)
	Open       func(*firestore.Transaction, *firestore.DocumentRef, string, string) error
}

type ResourceLinks struct {
	Affiliation   func(*firestore.Transaction, *firestore.DocumentRef, string, string, string, *enterprise.AffiliationChange) (*enterprise.OrganizationAffiliation, error)
	Organizations func(*firestore.Transaction, *firestore.DocumentRef, string, string, bool) ([]enterprise.Link, []enterprise.Link, error)
	Teams         func(*firestore.Transaction, *firestore.DocumentRef, string, string, bool, []enterprise.Link) ([]enterprise.Link, error)
}

type Enterprise struct{ store enterprisedb.Store }

func New(db *firestore.Client, channel string, membership Membership) *Enterprise {
	return &Enterprise{store: enterprisedb.Store{
		DB: db, Channel: channel, WriteRole: membership.WriteRole, OtherOwner: membership.OtherOwner,
		Role: membership.Role, ParentIDs: membership.ParentIDs, OpenEnterprise: membership.Open,
	}}
}

func (e *Enterprise) NavigationFacts(tx *firestore.Transaction, root *firestore.DocumentRef, actor string) (map[string]string, bool, error) {
	return e.store.NavigationFacts(tx, root, actor)
}

func (e *Enterprise) CreateFromConversation(tx *firestore.Transaction, root *firestore.DocumentRef, actor, id, name string) error {
	return e.store.CreateFromConversation(tx, root, actor, id, name)
}

func Register(mux *http.ServeMux, auth governancehttp.Authenticator, responses governancehttp.ErrorResponses, entry *Enterprise, links ResourceLinks) {
	handler := enterprisehttp.Handler{Auth: auth, ErrorResponses: responses}
	if entry != nil {
		store := entry.store
		store.Affiliation, store.Organizations, store.Teams = links.Affiliation, links.Organizations, links.Teams
		handler.Store, handler.Governance = store, store
	}
	httpapi.RegisterEnterprises(mux, handler)
}

func ErrorResponses() governancehttp.ErrorResponses { return enterprisehttp.ErrorResponses() }

func MembershipScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (bool, error) {
	return enterprisedb.MembershipScope(tx, root, id)
}

func ResourceScope(tx *firestore.Transaction, root *firestore.DocumentRef, id string) (enterprise.Scope, error) {
	return enterprisedb.ResourceScope(tx, root, id)
}

func CanStartCreation(tx *firestore.Transaction, root *firestore.DocumentRef, actor string) (bool, error) {
	return enterprisedb.CanStartCreation(tx, root, actor)
}
