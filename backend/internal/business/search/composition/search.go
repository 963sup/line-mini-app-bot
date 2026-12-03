// Package composition assembles the current repository search source.
package composition

import (
	"context"

	repocontract "github.com/963sup/line-mini-app-bot/internal/business/repository"
	"github.com/963sup/line-mini-app-bot/internal/business/search"
	"github.com/963sup/line-mini-app-bot/internal/business/search/internal/adapter/repository"
)

func Repositories(discovery interface {
	ListPublicRepositories(context.Context, string, string) (repocontract.DiscoveryPage, error)
}) search.Service {
	return search.Service{Repositories: repository.Source{Discover: discovery.ListPublicRepositories}}
}
