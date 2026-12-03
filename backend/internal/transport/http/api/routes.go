package httpapi

import (
	"context"
	"net/http"
	"sync"

	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"github.com/getkin/kin-openapi/openapi3"
)

var Spec = sync.OnceValues(func() (*openapi3.T, error) {
	spec, err := publicapi.GetSpec()
	if err != nil {
		return nil, err
	}
	if err := spec.Validate(context.Background()); err != nil {
		return nil, err
	}
	return spec, nil
})

func routeHandler(server contractServer) http.Handler {
	return publicapi.HandlerWithOptions(server, publicapi.StdHTTPServerOptions{ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
		httptransport.WriteAPIError(w, 400, "invalid_input", "請求參數無效。")
	}})
}

func withMiddleware(handler http.Handler, wrap func(http.Handler) http.Handler) http.Handler {
	if wrap != nil {
		return wrap(handler)
	}
	return handler
}
