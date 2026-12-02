package summaryhttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSummaryWorkerRequiresAuthentication(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/internal/summary", strings.NewReader(`{"group":"g","id":"job"}`))
	w := httptest.NewRecorder()
	SummaryWorker(nil, nil)(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", w.Code)
	}
}

type workerCheck func(context.Context, string) error

func (f workerCheck) Verify(ctx context.Context, token string) error { return f(ctx, token) }

func TestWorkerAuthenticatesBeforeParsingJob(t *testing.T) {
	for _, tc := range []struct {
		name          string
		headers       []string
		calls, status int
	}{
		{"ambiguous", []string{"Bearer approved", "Bearer rejected"}, 0, 401},
		{"verifier rejection", []string{"Bearer rejected"}, 1, 401},
		{"verified malformed job", []string{"Bearer approved"}, 1, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			verify := workerCheck(func(_ context.Context, token string) error {
				calls++
				if token != "approved" {
					return errors.New("rejected")
				}
				return nil
			})
			r := httptest.NewRequest(http.MethodPost, "/internal/summary", strings.NewReader("{}"))
			for _, v := range tc.headers {
				r.Header.Add("Authorization", v)
			}
			w := httptest.NewRecorder()
			SummaryWorker(nil, verify)(w, r)
			if w.Code != tc.status || calls != tc.calls {
				t.Fatalf("status=%d calls=%d", w.Code, calls)
			}
		})
	}
}
