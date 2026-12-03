package httptransport

import (
	"context"
	"net/http"
)

// ServePublicRead makes the response contingent on the credentials and facts used by this request.
func ServePublicRead(w http.ResponseWriter, r *http.Request, principal context.Context, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}, actor string, prepare func(context.Context) (context.Context, func(context.Context) (bool, error)), next http.Handler) {
	delivery := w
	if r.Method == http.MethodPost && r.Header.Get("Idempotency-Key") != "" {
		delivery = committedCreationResponse{w}
	}
	ctx, verify := prepare(principal)
	guarded := GuardReadDelivery(delivery, actor, func() (string, string, bool) {
		return AuthenticatePublicRead(auth, delivery, r)
	}, func() (bool, error) { return verify(ctx) })
	next.ServeHTTP(guarded, r.WithContext(ctx))
}

// GuardReadDelivery rechecks the actor and the projected data immediately before sending JSON.
func GuardReadDelivery(w http.ResponseWriter, actor string, authenticate func() (string, string, bool), verify func() (bool, error)) http.ResponseWriter {
	return GuardJSON(w, func() bool {
		current, _, ok := authenticate()
		if !ok {
			return false
		}
		if current != actor {
			WriteAPIError(w, 403, "forbidden", "身分已變更。")
			return false
		}
		if allowed, err := verify(); err != nil || !allowed {
			if err == nil {
				WriteAPIError(w, 404, "not_found", "找不到此資源。")
			} else {
				WriteAPIError(w, 503, "unavailable", "暫時無法確認讀取權限。")
			}
			return false
		}
		return true
	})
}
