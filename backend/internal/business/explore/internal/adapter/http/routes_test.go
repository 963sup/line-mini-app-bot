package explorehttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	searchquery "github.com/963sup/line-mini-app-bot/internal/business/search"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type authenticatedActor struct{}

func (authenticatedActor) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	return "actor", "", true
}

type firstPageSource struct{ t *testing.T }

func (s firstPageSource) ListPublicRepositories(_ context.Context, actor, position string) (searchquery.Page, error) {
	s.t.Helper()
	if actor != "actor" || position != "" {
		s.t.Fatalf("unexpected source scope: actor=%q position=%q", actor, position)
	}
	return searchquery.Page{Items: []searchquery.Item{{ID: "repo-1", DisplayName: "Alpha"}}}, nil
}

func TestExploreCursorHTTPBaseline(t *testing.T) {
	for _, tc := range []struct {
		name, suffix string
		status       int
	}{
		{"omitted", "", http.StatusOK},
		{"empty", "&cursor=", http.StatusOK},
		{"invalid", "&cursor=invalid", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			Register(mux, searchquery.Service{Repositories: firstPageSource{t}}, authenticatedActor{})
			recorder := httptest.NewRecorder()
			mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/explore?type=repository&q=alpha"+tc.suffix, nil))
			if recorder.Code != tc.status {
				t.Fatalf("status = %d, want %d, body = %s", recorder.Code, tc.status, recorder.Body)
			}
			if tc.status == http.StatusOK {
				var page publicapi.ExplorePage
				want := publicapi.ExploreItem{Type: publicapi.ExploreItemTypeRepository, Id: "repo-1", DisplayName: "Alpha"}
				if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil || len(page.Items) != 1 || page.Items[0] != want || page.NextCursor != "" {
					t.Fatalf("first page = %s (%v)", recorder.Body, err)
				}
			}
		})
	}
}

type unauthenticatedActor struct{}

func (unauthenticatedActor) Authenticate(w http.ResponseWriter, _ *http.Request) (string, string, bool) {
	w.WriteHeader(http.StatusUnauthorized)
	return "", "", false
}

func TestAnonymousExploreStopsBeforeSearch(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, nil, unauthenticatedActor{})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/explore?type=repository&q=alpha", nil))
	if response.Code != http.StatusUnauthorized || response.Body.Len() != 0 || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("anonymous search: %d %s %v", response.Code, response.Body, response.Header())
	}
}

type withdrawnResult struct{ reads int }

func (s *withdrawnResult) ListPublicRepositories(_ context.Context, _, _ string) (searchquery.Page, error) {
	s.reads++
	if s.reads == 1 {
		return searchquery.Page{Items: []searchquery.Item{{ID: "withdrawn", DisplayName: "Alpha"}}}, nil
	}
	return searchquery.Page{}, nil
}

func TestExploreWithholdsPageAfterVisibilityWithdrawal(t *testing.T) {
	source := &withdrawnResult{}
	mux := http.NewServeMux()
	Register(mux, searchquery.Service{Repositories: source}, authenticatedActor{})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/explore?type=repository&q=alpha", nil))
	if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "withdrawn") || source.reads != 2 {
		t.Fatalf("withdrawn search result: %d %s (reads %d)", response.Code, response.Body, source.reads)
	}
}
