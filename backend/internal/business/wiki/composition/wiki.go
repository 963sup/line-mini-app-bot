// Package composition exposes Wiki's HTTP registration to bootstrap.
package composition

import (
	"context"
	"github.com/963sup/line-mini-app-bot/internal/business/change"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"net/http"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	wikidb "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/adapter/firestore"
	wikihttp "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/adapter/http"
	wikiapp "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/application"
)

type Dependencies struct {
	Byline       func(*firestore.Transaction, string, string) (*identity.Attribution, error)
	Repositories interface {
		ContentScope(context.Context, string, string) (repository.ContentScope, error)
	}
	AllowsRepository func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
}

func Register(mux *http.ServeMux, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}, client *firestore.Client, channel string, deps Dependencies) {
	var service *wikiapp.Service
	if client != nil && deps.Repositories != nil {
		service = &wikiapp.Service{
			Repositories: deps.Repositories,
			Store:        &wikidb.Store{Client: client, Byline: deps.Byline, ChannelID: channel, AllowsRepository: deps.AllowsRepository},
		}
	}
	wikihttp.Register(mux, service, auth)
}

func Versions(tx *firestore.Transaction, parent *firestore.DocumentRef, id string, versions [2]int64) ([2]change.Version, error) {
	return wikidb.Versions(tx, parent, id, versions)
}
