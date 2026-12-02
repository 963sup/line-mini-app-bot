package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/platform/googleoidc"
	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"golang.org/x/sync/errgroup"
)

func registerCandidate(mux *http.ServeMux, liffID string) {
	mux.HandleFunc("GET /api/v1/miniapp/config", func(w http.ResponseWriter, r *http.Request) {
		httptransport.WriteJSON(w, http.StatusOK, publicapi.MiniAppConfig{LiffId: liffID})
	})
	mux.HandleFunc("GET /api/v1/me", func(w http.ResponseWriter, r *http.Request) {
		httptransport.WriteAPIError(w, http.StatusUnauthorized, "unauthorized", "請先登入。")
	})
}

func registerDelivery(mux *http.ServeMux, summaries, quantities func(context.Context) error) error {
	target, err := url.Parse(os.Getenv("SUMMARY_TASK_URL"))
	email := os.Getenv("DELIVERY_SCHEDULER_ACCOUNT")
	if err != nil || target.Scheme != "https" || target.Host == "" || target.Path != "/internal/summary" || target.User != nil || target.RawQuery != "" || target.Fragment != "" || email == "" {
		return errors.New("scheduled delivery requires a canonical HTTPS task URL and scheduler identity")
	}
	target.Path = "/internal/delivery"
	verify := googleoidc.Verifier{Audience: target.String(), Email: email}
	mux.HandleFunc("POST /internal/delivery", scheduledDelivery(verify.Expiry, summaries, quantities))
	return nil
}

// Cloud Scheduler serializes invocations of one job. Every attempt is
// authenticated independently, and all work ends inside the admitted request.
func scheduledDelivery(verify func(context.Context, string) (time.Time, error), summaries, quantities func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.Fields(r.Header.Get("Authorization"))
		if len(r.Header.Values("Authorization")) != 1 || len(token) != 2 || !strings.EqualFold(token[0], "Bearer") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		expiry, err := verify(r.Context(), token[1])
		if err != nil || !expiry.After(time.Now()) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		ctx, cancel := context.WithDeadline(r.Context(), expiry)
		defer cancel()
		var work errgroup.Group
		for _, batchWork := range []struct {
			run     func(context.Context) error
			timeout time.Duration
		}{{summaries, 90 * time.Second}, {quantities, 50 * time.Second}} {
			if batchWork.run != nil {
				work.Go(func() error {
					batch, stop := context.WithTimeout(ctx, batchWork.timeout)
					defer stop()
					return batchWork.run(batch)
				})
			}
		}
		if err := work.Wait(); err != nil || ctx.Err() != nil {
			slog.WarnContext(ctx, "scheduled delivery deferred")
			http.Error(w, "delivery deferred", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
