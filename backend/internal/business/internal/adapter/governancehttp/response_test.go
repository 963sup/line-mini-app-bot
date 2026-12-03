package governancehttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type authenticatedActor struct{}

func (authenticatedActor) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	return "actor", "", true
}

func TestGovernanceDeliveryRechecksQueriesOnly(t *testing.T) {
	missing := errors.New("scope missing")
	responses := ResourceErrors(errors.New("invalid"), missing, errors.New("conflict"))
	for _, tc := range []struct {
		method                string
		wantStatus, wantCalls int
	}{
		{http.MethodGet, http.StatusNotFound, 2},
		{http.MethodHead, http.StatusNotFound, 2},
		{http.MethodPost, http.StatusOK, 1},
	} {
		t.Run(tc.method, func(t *testing.T) {
			calls := 0
			rec := httptest.NewRecorder()
			responses.Serve(rec, httptest.NewRequest(tc.method, "/", nil), authenticatedActor{}, true, func(context.Context, string) (any, error) {
				calls++
				if calls == 2 {
					return nil, missing
				}
				return "private enterprise details", nil
			})
			if rec.Code != tc.wantStatus || calls != tc.wantCalls || (rec.Code != 200 && strings.Contains(rec.Body.String(), "private enterprise details")) {
				t.Fatalf("calls=%d response=%d %s", calls, rec.Code, rec.Body)
			}
		})
	}
}
