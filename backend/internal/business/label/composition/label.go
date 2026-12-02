// Package composition assembles label commands, HTTP handlers, and transaction reads.
package composition

import (
	"context"
	"net/http"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/label"
	labeldb "github.com/963sup/line-mini-app-bot/internal/business/label/internal/adapter/firestore"
	labelhttp "github.com/963sup/line-mini-app-bot/internal/business/label/internal/adapter/http"
	labelapp "github.com/963sup/line-mini-app-bot/internal/business/label/internal/application"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

type Dependencies struct {
	ResolveScope     func(context.Context, string, string) (repository.ContentScope, error)
	AllowsRepository func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
}

type scopeResolver func(context.Context, string, string) (repository.ContentScope, error)

func (resolve scopeResolver) ContentScope(ctx context.Context, actor, id string) (repository.ContentScope, error) {
	return resolve(ctx, actor, id)
}

type Labels struct {
	store   labeldb.Store
	service labelapp.Service
}

func New(client *firestore.Client, channel string, deps Dependencies) *Labels {
	labels := &Labels{store: labeldb.Store{Client: client, ChannelID: channel, AllowsRepository: deps.AllowsRepository}}
	labels.service.Store = &labels.store
	if deps.ResolveScope != nil {
		labels.service.Repositories = scopeResolver(deps.ResolveScope)
	}
	return labels
}

func Register(mux *http.ServeMux, labels *Labels, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}) {
	var service *labelapp.Service
	if labels != nil {
		service = &labels.service
	}
	labelhttp.Register(mux, service, auth)
}

// LabelsExist reads label references after the caller has checked content permissions.
func (labels *Labels) LabelsExist(tx *firestore.Transaction, repositoryID string, ids []string) (bool, error) {
	return labels.store.LabelsExist(tx, repositoryID, ids)
}

func (labels *Labels) Create(ctx context.Context, actor, repositoryID, key, name string) (label.Label, error) {
	return labels.service.Create(ctx, actor, repositoryID, key, name)
}

func (labels *Labels) Rename(ctx context.Context, actor, repositoryID, id, expected, name string) (label.Label, error) {
	return labels.service.Rename(ctx, actor, repositoryID, id, expected, name)
}
