package explorehttp

import (
	"context"
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/business/explore"
	"net/http"
	"slices"
	"time"

	searchquery "github.com/963sup/line-mini-app-bot/internal/business/search"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}

type server struct {
	service explore.Searcher
	auth    Authenticator
}

var _ httpapi.ExploreServer = (*server)(nil)

func Register(mux *http.ServeMux, service explore.Searcher, auth Authenticator) {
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
	guarded := httptransport.GuardReadDelivery(w, actor, func() (string, string, bool) { return s.auth.Authenticate(w, r) }, func() (bool, error) {
		current, e := s.service.Search(ctx, actor, string(params.Type), params.Q, cursor)
		return current.NextCursor == page.NextCursor && slices.Equal(current.Items, page.Items), e
	})
	httptransport.WriteJSON(guarded, http.StatusOK, publicapi.ExplorePage{Items: items, NextCursor: page.NextCursor})
}
