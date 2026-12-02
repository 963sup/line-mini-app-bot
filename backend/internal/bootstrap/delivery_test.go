package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCandidateExecutionBoundary(t *testing.T) {
	t.Setenv("LINE_MINI_APP_ENV", "published")
	t.Setenv("LINE_MINI_APP_PUBLISHED_CHANNEL_ID", "123")
	t.Setenv("LINE_MINI_APP_PUBLISHED_LIFF_ID", "123-abc")
	t.Setenv("LINE_MINI_APP_PUBLISHED_ENDPOINT_URL", "https://example.test/miniapp")
	// These settings would fail production composition. A candidate must
	// reach its listener without constructing the DB, LINE, model or publisher.
	t.Setenv("GOOGLE_CLOUD_PROJECT", "missing-project")
	t.Setenv("LINE_MESSAGING_API_PROVIDER_ID", "invalid")
	t.Setenv("OBJECT_QUANTITY_PUBSUB_TOPIC", "invalid")
	for _, role := range []string{"", "latest", "candidate"} {
		t.Setenv("RUNTIME_EXECUTION_ROLE", role)
		called := false
		err := runServer(func(mux *http.ServeMux) error {
			called = true
			for _, test := range []struct {
				method, path string
				want         int
			}{
				{"GET", "/api/v1/miniapp/config", 200}, {"GET", "/miniapp/document-recognition", 200},
				{"GET", "/api/v1/me", 401}, {"POST", "/internal/summary", 404}, {"POST", "/internal/delivery", 404},
				{"POST", "/webhooks/line/2012305727", 404}, {"POST", "/api/v1/session", 404}, {"PATCH", "/api/v1/repositories/x", 404},
			} {
				req := httptest.NewRequest(test.method, test.path, nil)
				req.Header.Set("Authorization", "Bearer existing")
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, req)
				if w.Code != test.want {
					t.Errorf("%s %s = %d, want %d", test.method, test.path, w.Code, test.want)
				}
			}
			return nil
		})
		if called != (role == "candidate") || (err == nil) != called {
			t.Fatalf("role %q listener=%v err=%v", role, called, err)
		}
	}
}

func TestScheduledDeliveryAdmission(t *testing.T) {
	for _, tc := range []struct {
		name, token string
		valid       bool
		remaining   time.Duration
		status      int
	}{
		{"absent", "", false, time.Hour, 401}, {"wrong identity", "bad", false, time.Hour, 401},
		{"expired", "ok", true, -time.Hour, 401}, {"complete", "ok", true, time.Hour, 204},
		{"expires during batch", "ok", true, 30 * time.Millisecond, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/internal/delivery", nil)
			if tc.token != "" {
				r.Header.Set("Authorization", "Bearer "+tc.token)
			}
			called := false
			verify := func(context.Context, string) (time.Time, error) {
				if !tc.valid {
					return time.Time{}, errors.New("refused")
				}
				return time.Now().Add(tc.remaining), nil
			}
			w := httptest.NewRecorder()
			scheduledDelivery(verify, func(ctx context.Context) error {
				called = true
				if tc.status == 503 {
					<-ctx.Done()
					return ctx.Err()
				}
				return nil
			}, nil)(w, r)
			if w.Code != tc.status || called != (tc.status != 401) {
				t.Fatalf("status %d, executed %v", w.Code, called)
			}
		})
	}
}
