package statisticshttp

import (
	repostats "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/statistics"
	statsentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity/statistics"
)

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"github.com/getkin/kin-openapi/openapi3filter"
	middleware "github.com/oapi-codegen/nethttp-middleware"
)

type (
	Authenticator interface {
		Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
	}
	statisticsServer struct {
		service *repostats.Service
		auth    Authenticator
	}
)

var _ httpapi.StatisticsServer = (*statisticsServer)(nil)

func Register(mux *http.ServeMux, service *repostats.Service, auth Authenticator) {
	spec, err := httpapi.Spec()
	if err != nil {
		panic(err)
	}
	httpapi.RegisterStatistics(mux, &statisticsServer{service: service, auth: auth}, func(next http.Handler) http.Handler {
		document := *spec
		validate := middleware.OapiRequestValidatorWithOptions(&document, &middleware.Options{
			DoNotValidateServers: true,
			Options: openapi3filter.Options{AuthenticationFunc: func(ctx context.Context, _ *openapi3filter.AuthenticationInput) error {
				if _, ok := authentication.FromContext(ctx); !ok {
					return errors.New("unverified identity")
				}
				return nil
			}},
			ErrorHandlerWithOpts: func(_ context.Context, _ error, w http.ResponseWriter, _ *http.Request, _ middleware.ErrorHandlerOpts) {
				httptransport.WriteAPIError(w, 400, "invalid_input", "請求資料不符合統計契約。")
			},
		})(next)
		return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			user, name, ok := auth.Authenticate(w, r)
			if !ok {
				return
			}
			if service == nil {
				httptransport.WriteAPIError(w, 503, "not_configured", "統計尚未啟用。")
				return
			}
			if r.Method == http.MethodHead {
				r = r.Clone(r.Context())
				r.Method = http.MethodGet
			}
			if !httptransport.ValidateUniqueQuery(w, r) {
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()
			validate.ServeHTTP(w, r.WithContext(authentication.WithPrincipal(ctx, authentication.Principal{ID: user, Name: name})))
		}))
	})
}

func (s *statisticsServer) GetRepositoryStatistics(w http.ResponseWriter, r *http.Request, repositoryID string) {
	u, _ := authentication.FromContext(r.Context())
	v, e := s.service.Get(r.Context(), u.ID, repositoryID)
	if e != nil {
		if errors.Is(e, statsentity.ErrNotFound) {
			httptransport.WriteAPIError(w, 404, "not_found", "找不到此空間。")
		} else {
			httptransport.WriteAPIError(w, 503, "unavailable", "統計讀取失敗，請重新載入。")
		}
		return
	}
	guarded := httptransport.GuardReadDelivery(w, u.ID, func() (string, string, bool) {
		// Revalidate the request credentials even when the handler has an authenticated principal.
		return s.auth.Authenticate(w, r.WithContext(authentication.WithPrincipal(r.Context(), authentication.Principal{})))
	}, func() (bool, error) {
		current, err := s.service.Get(r.Context(), u.ID, repositoryID)
		if errors.Is(err, statsentity.ErrNotFound) {
			return false, nil
		}
		// The observation time changes on every read. Compare the disclosed counts.
		current.ObservedAt = v.ObservedAt
		return current == v, err
	})
	httptransport.WriteJSON(guarded, 200, publicapi.RepositoryStatistics{TotalOpenIssues: v.TotalOpenIssues, LinkedProjects: v.LinkedProjects, OpenIssues: v.OpenIssues, InProgressIssues: v.InProgressIssues, CompletedIssues: v.CompletedIssues, Discussions: v.Discussions, Milestones: v.Milestones, Projects: v.Projects, ObservedAt: v.ObservedAt})
}
