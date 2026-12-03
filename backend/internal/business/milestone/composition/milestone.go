// Package composition assembles milestone queries, commands, and transaction reads.
package composition

import (
	"context"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"net/http"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/milestone"
	milestonedb "github.com/963sup/line-mini-app-bot/internal/business/milestone/internal/adapter/firestore"
	milestonehttp "github.com/963sup/line-mini-app-bot/internal/business/milestone/internal/adapter/http"
	milestoneapp "github.com/963sup/line-mini-app-bot/internal/business/milestone/internal/application"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

type Dependencies struct {
	Byline           func(*firestore.Transaction, string, string) (*identity.Attribution, error)
	ResolveScope     func(context.Context, string, string) (repository.ContentScope, error)
	AllowsRepository func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	CountIssues      func(*firestore.Transaction, *firestore.DocumentRef, string) (repository.IssueCounts, error)
}

type scopeResolver func(context.Context, string, string) (repository.ContentScope, error)

func (resolve scopeResolver) ContentScope(ctx context.Context, actor, id string) (repository.ContentScope, error) {
	return resolve(ctx, actor, id)
}

type Milestones struct {
	store   milestonedb.Store
	service milestoneapp.Service
}

func New(client *firestore.Client, channel string, deps Dependencies) *Milestones {
	m := &Milestones{store: milestonedb.Store{Client: client, Byline: deps.Byline, ChannelID: channel, AllowsRepository: deps.AllowsRepository, CountIssues: deps.CountIssues}}
	m.service.Store = &m.store
	if deps.ResolveScope != nil {
		m.service.Repositories = scopeResolver(deps.ResolveScope)
	}
	return m
}

func Register(mux *http.ServeMux, m *Milestones, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}) {
	var service *milestoneapp.Service
	if m != nil {
		service = &m.service
	}
	milestonehttp.Register(mux, service, auth)
}

func (m *Milestones) MilestoneExists(tx *firestore.Transaction, repositoryID, id string) (bool, error) {
	return m.store.MilestoneExists(tx, repositoryID, id)
}

func CountRepositoryMilestones(tx *firestore.Transaction, repository *firestore.DocumentRef) (int64, error) {
	return milestonedb.CountRepositoryMilestones(tx, repository)
}

func (m *Milestones) Get(ctx context.Context, actor, repositoryID, id string) (milestone.Milestone, error) {
	return m.service.Get(ctx, actor, repositoryID, id)
}

func (m *Milestones) List(ctx context.Context, actor, repositoryID, cursor string) (milestone.Page, error) {
	return m.service.List(ctx, actor, repositoryID, cursor)
}

func (m *Milestones) Create(ctx context.Context, actor, repositoryID, key string, content milestone.Content) (milestone.Milestone, error) {
	return m.service.Create(ctx, actor, repositoryID, key, content)
}

func (m *Milestones) Update(ctx context.Context, actor, repositoryID, id string, input milestone.Update) (milestone.Milestone, error) {
	return m.service.Update(ctx, actor, repositoryID, id, input)
}
