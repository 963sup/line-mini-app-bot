package explorehttp

import (
	"context"
	"errors"
	"net/http"
	"time"

	searchquery "github.com/963sup/line-mini-app-bot/internal/business/search/application/query"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}

type Searcher interface {
	Search(ctx context.Context, actor, kind, name, cursor string) (searchquery.Page, error)
}

type server struct {
	service Searcher
	auth    Authenticator
}

var _ httpapi.ExploreServer = (*server)(nil)

func Register(mux *http.ServeMux, service Searcher, auth Authenticator) {
	httpapi.RegisterExplore(mux, &server{service: service, auth: auth})
}

func (s *server) SearchExplore(w http.ResponseWriter, r *http.Request, params publicapi.SearchExploreParams) {
	w.Header().Set("Cache-Control", "no-store")
	actor, _, ok := s.auth.Authenticate(w, r)
	if !ok {
		return
	}
	if string(params.Type) != string(publicapi.ExploreItemTypeRepository) {
		httptransport.WriteServiceError(w, http.StatusBadRequest, "invalid_request", "搜尋類型無效。", searchquery.ErrInput)
		return
	}
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	page, err := s.service.Search(ctx, actor, string(params.Type), params.Q, cursor)
	if err != nil {
		if errors.Is(err, searchquery.ErrInput) {
			httptransport.WriteServiceError(w, http.StatusBadRequest, "invalid_request", "搜尋條件或分頁游標無效。", err)
			return
		}
		httptransport.WriteServiceError(w, http.StatusServiceUnavailable, "unavailable", "暫時無法搜尋，請重試。", err)
		return
	}
	items := make([]publicapi.ExploreItem, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, publicapi.ExploreItem{
			Type: publicapi.ExploreItemTypeRepository, Id: item.ID, DisplayName: item.DisplayName,
		})
	}
	httptransport.WriteJSON(w, http.StatusOK, publicapi.ExplorePage{Items: items, NextCursor: page.NextCursor})
}
