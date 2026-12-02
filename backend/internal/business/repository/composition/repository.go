// Package composition assembles Repository's transports and transaction operations.
package composition

import (
	"context"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/adapter/firestore"
	spacedb "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/adapter/firestore/space"
	repohttp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/adapter/http"
	spacehttp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/adapter/http/space"
	statisticshttp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/adapter/http/statistics"
	repoline "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/adapter/line"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application"
	spaceapp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/space"
	statapp "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/statistics"
	repoentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
)

type Dependencies struct {
	ConsumeBinding        func(*firestore.Transaction, *firestore.DocumentRef, auth.Binding, time.Time, string) error
	OwnedOrganizations    func(context.Context, string) ([]string, error)
	FormalOwners          func(*firestore.Transaction, *firestore.DocumentRef, string) ([]string, error)
	ActiveAccount         func(*firestore.Transaction, string) (bool, error)
	OrganizationVisible   func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	VerifyGroupMember     func(context.Context, string, string) (bool, error)
	CheckResourceLocation func(*firestore.Transaction, *firestore.DocumentRef, repository.NumberedResource) error
	CountIssues           func(*firestore.Transaction, *firestore.DocumentRef) (repository.IssueCounts, error)
	CountDiscussions      func(*firestore.Transaction, *firestore.DocumentRef) (int64, error)
	CountMilestones       func(*firestore.Transaction, *firestore.DocumentRef) (int64, error)
	CountProjects         func(*firestore.Transaction, string, string, string) (int64, error)
}

type Repositories struct {
	store    repodb.Store
	catalog  repoapp.Service
	bindings repoapp.Bindings
}

func New(client *firestore.Client, channel string, deps Dependencies) *Repositories {
	r := &Repositories{store: repodb.Store{
		Client: client, ChannelID: channel, ConsumeBinding: deps.ConsumeBinding,
		OwnedOrganizations: deps.OwnedOrganizations, FormalOwners: deps.FormalOwners, ActiveAccount: deps.ActiveAccount,
		OrganizationVisible: deps.OrganizationVisible, CheckResourceLocation: deps.CheckResourceLocation, CountIssues: deps.CountIssues,
		CountDiscussions: deps.CountDiscussions, CountMilestones: deps.CountMilestones, CountProjects: deps.CountProjects,
	}}
	r.catalog = repoapp.Service{Store: &r.store, Governance: &r.store, Collaborations: &r.store, AddressWriter: &r.store, VerifyGroupMember: deps.VerifyGroupMember}
	r.bindings = repoapp.Bindings{Store: &r.store}
	return r
}

func Register(mux *http.ServeMux, r *Repositories, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}) {
	var catalog *repoapp.Service
	var spaces *spaceapp.Service
	var stats *statapp.Service
	if r != nil {
		catalog = &r.catalog
		spaces = &spaceapp.Service{Repositories: catalog, Store: &spacedb.Store{Client: r.store.Client, ChannelID: r.store.ChannelID, AllowsRepository: r.AllowsRepository}}
		stats = &statapp.Service{Store: &r.store}
	}
	repohttp.Register(mux, catalog, auth)
	spacehttp.Register(mux, spaces, auth)
	statisticshttp.Register(mux, stats, auth)
}

func (r *Repositories) ContentScope(ctx context.Context, actor, id string) (repository.ContentScope, error) {
	return r.catalog.ContentScope(ctx, actor, id)
}

func (r *Repositories) LookupVisibleReference(ctx context.Context, actor, id string) (referenceID, ownerType, ownerID string, found bool, err error) {
	return r.catalog.LookupVisibleReference(ctx, actor, id)
}

func (r *Repositories) ListDiscoverable(ctx context.Context, actor, cursor string) (repository.DiscoveryPage, error) {
	if r == nil {
		return (repoapp.Discovery{}).ListDiscoverable(ctx, actor, cursor)
	}
	return (repoapp.Discovery{Store: &r.store}).ListDiscoverable(ctx, actor, cursor)
}

func (r *Repositories) AllowsRepository(tx *firestore.Transaction, id, owner, actor string, permission auth.RepositoryPermission) (bool, error) {
	return r.store.AllowsRepository(tx, id, owner, actor, permission)
}

func (r *Repositories) CanReadOwned(tx *firestore.Transaction, id, kind, owner, actor string) (bool, error) {
	return r.store.CanReadOwned(tx, id, kind, owner, actor)
}

func (r *Repositories) CreateNumberedResource(ctx context.Context, command repository.NumberedCreation, create func(context.Context, *firestore.Transaction, repository.NumberedResource) error) (repository.NumberedResource, error) {
	return r.store.CreateNumberedResource(ctx, command, create)
}

func (r *Repositories) CreateRepository(ctx context.Context, actor, id, name, ownerType, owner, slug string) error {
	return r.store.CreateRepository(ctx, actor, id, name, repoentity.OwnerType(ownerType), owner, slug)
}

func (r *Repositories) SetCollaboration(ctx context.Context, id, actor, target string, role auth.RepositoryRole) error {
	return r.store.SetCollaboration(ctx, id, actor, target, role)
}

func SpaceReferenceName(tx *firestore.Transaction, channel *firestore.DocumentRef, repositoryID, id string) (string, error) {
	return spacedb.ReferenceName(tx, channel, repositoryID, id)
}

func CheckSpaceAssignment(tx *firestore.Transaction, repository *firestore.DocumentRef, id string) error {
	return spacedb.CheckAssignment(tx, repository, id)
}

func (r *Repositories) LINEObserver() linetransport.Observer {
	var observer repoline.Observer
	if r != nil {
		observer.Bindings = &r.bindings
	}
	return linetransport.Observer{Observe: observer.Observe, Failure: "repository temporarily unavailable"}
}

func (r *Repositories) EngineeringHandler(appURL string) linetransport.Handler {
	var catalog *repoapp.Service
	if r != nil {
		catalog = &r.catalog
	}
	return repoline.EngineeringHandler(appURL, catalog)
}

func (r *Repositories) LinkedRepositoryID(ctx context.Context, group string) (string, error) {
	return r.bindings.LinkedRepositoryID(ctx, group)
}
