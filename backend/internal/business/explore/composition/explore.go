// Package composition registers the Explore HTTP entry point.
package composition

import (
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/explore"
	explorehttp "github.com/963sup/line-mini-app-bot/internal/business/explore/internal/adapter/http"
)

func Register(mux *http.ServeMux, service explore.Searcher, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}) {
	explorehttp.Register(mux, service, auth)
}
