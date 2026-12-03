// Package composition assembles Project while keeping its implementation private.
package composition

import (
	"context"
	"net/http"

	authorizationapp "github.com/963sup/line-mini-app-bot/internal/business/authorization"

	"cloud.google.com/go/firestore"
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
	projectdb "github.com/963sup/line-mini-app-bot/internal/business/project/internal/adapter/firestore"
	projecthttp "github.com/963sup/line-mini-app-bot/internal/business/project/internal/adapter/http"
	projectsource "github.com/963sup/line-mini-app-bot/internal/business/project/internal/adapter/repository"
	projectapp "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application"
	projectentity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

type AccessReaders = projectdb.AccessReaders

type Dependencies struct {
	Access              AccessReaders
	OrganizationVisible func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	ReadReference       func(*firestore.Transaction, string, string, authorizationapp.RepositoryPermission) (bool, error)
	RepositoryAccess    func(*firestore.Transaction, string, string, string, string) (bool, error)
	Issue               func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, string, error)
	Discussion          func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
	Object              func(*firestore.Transaction, *firestore.DocumentRef, string, string) (projectcontract.ObjectProgress, error)
	LookupRepository    func(ctx context.Context, actor, id string) (referenceID, ownerType, ownerID string, found bool, err error)
}

type Projects struct {
	store   projectdb.Store
	service projectapp.Service
}

func New(db *firestore.Client, channel string, d Dependencies) *Projects {
	p := &Projects{store: projectdb.Store{
		Access: d.Access, Client: db, ChannelID: channel, OrganizationVisible: d.OrganizationVisible,
		Sources: projectdb.SourceReaders{ReadReference: d.ReadReference, RepositoryAccess: d.RepositoryAccess, Issue: d.Issue, Discussion: d.Discussion, Object: d.Object},
	}}
	p.service = projectapp.Service{ChangeAccess: p.store.ChangeAccess, Store: &p.store, AuthorizeOrganization: p.store.AuthorizeOrganization, Sources: projectsource.Sources{Lookup: d.LookupRepository}}
	return p
}

func Register(mux *http.ServeMux, p *Projects, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
},
) {
	var svc *projectapp.Service
	if p != nil {
		svc = &p.service
	}
	projecthttp.Register(mux, svc, auth)
}

func (p *Projects) LookupVisibleOwnerID(ctx context.Context, actor, ownerType, ownerID, id string) (string, error) {
	return p.service.LookupVisibleOwnerID(ctx, actor, ownerType, ownerID, id)
}

func (p *Projects) CheckReference(tx *firestore.Transaction, actor, ownerType, ownerID, id string) error {
	return p.store.CheckReference(tx, actor, ownerType, ownerID, id)
}

// RepositoryProjectCounter supplies the statistics query without constructing a Project service
// or requiring any Repository operations. Visibility is checked in the caller's transaction.
func RepositoryProjectCounter(db *firestore.Client, channel string, access AccessReaders) func(*firestore.Transaction, string, string, string, string) (int64, int64, error) {
	store := &projectdb.Store{Client: db, ChannelID: channel, Access: access}
	return store.CountRepositoryProjects
}

func (p *Projects) Create(ctx context.Context, actor, ownerType, ownerID, key, title string) (string, error) {
	item, err := p.service.Create(ctx, actor, ownerType, ownerID, key, projectentity.Content{Title: title})
	return item.ID, err
}
