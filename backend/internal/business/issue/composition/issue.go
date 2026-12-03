// Package composition assembles issue commands and queries and exposes owner-controlled transaction reads.
package composition

import (
	"context"
	"github.com/963sup/line-mini-app-bot/internal/business/change"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"net/http"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	storage "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/adapter/firestore"
	routes "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/adapter/http"
	app "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/application"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

type Dependencies struct {
	OrganizationMember func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	Byline             func(*firestore.Transaction, string, string) (*identity.Attribution, error)
	ResolveScope       func(context.Context, string, string) (repository.ContentScope, error)
	AllowsRepository   func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	Numbering          interface {
		CreateNumberedResource(context.Context, repository.NumberedCreation, func(context.Context, *firestore.Transaction, repository.NumberedResource) error) (repository.NumberedResource, error)
	}
	Labels interface {
		LabelsExist(*firestore.Transaction, string, []string) (bool, error)
	}
	Milestones interface {
		MilestoneExists(*firestore.Transaction, string, string) (bool, error)
	}
}

type scopeResolver func(context.Context, string, string) (repository.ContentScope, error)

func (r scopeResolver) ContentScope(ctx context.Context, actor, id string) (repository.ContentScope, error) {
	return r(ctx, actor, id)
}

func New(client *firestore.Client, channel string, d Dependencies) issue.Operations {
	return app.New(scopeResolver(d.ResolveScope), &storage.Store{
		Client: client, Byline: d.Byline, ChannelID: channel, AllowsRepository: d.AllowsRepository,
		OrganizationMember: d.OrganizationMember, Numbers: d.Numbering, Labels: d.Labels, Milestones: d.Milestones,
	})
}

func Register(mux *http.ServeMux, service issue.Operations, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}) {
	routes.Register(mux, service, auth)
}

func ProjectReference(tx *firestore.Transaction, parent *firestore.DocumentRef, repositoryID, id string) (string, string, error) {
	return storage.ProjectReference(tx, parent, repositoryID, id)
}

func RepositoryIssueCounts(tx *firestore.Transaction, parent *firestore.DocumentRef) (repository.IssueCounts, error) {
	return storage.RepositoryIssueCounts(tx, parent)
}

func MilestoneIssueCounts(tx *firestore.Transaction, parent *firestore.DocumentRef, id string) (repository.IssueCounts, error) {
	return storage.MilestoneIssueCounts(tx, parent, id)
}

func Versions(tx *firestore.Transaction, parent *firestore.DocumentRef, id string, versions [2]int64) ([2]change.Version, error) {
	return storage.Versions(tx, parent, id, versions)
}
