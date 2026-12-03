package statisticshttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"

	repostats "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/statistics"
	statsentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity/statistics"
)

type changingProjectCount struct{ reads int }

func (r *changingProjectCount) Statistics(context.Context, string, string) (statsentity.Statistics, error) {
	r.reads++
	if r.reads == 1 {
		return statsentity.Statistics{LinkedProjects: 1}, nil
	}
	return statsentity.Statistics{}, nil
}

type activeReader struct{}

func (activeReader) Authenticate(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	if _, cached := authentication.FromContext(r.Context()); cached {
		http.Error(w, "credential recheck reused cached principal", http.StatusInternalServerError)
		return "", "", false
	}
	return "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "", true
}

func TestStatisticsWithholdUndeliveredProjectCount(t *testing.T) {
	counts := &changingProjectCount{}
	mux := http.NewServeMux()
	Register(mux, &repostats.Service{Store: counts}, activeReader{})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/repositories/"+strings.Repeat("a", 32)+"/statistics", nil)
	result := httptest.NewRecorder()
	mux.ServeHTTP(result, request)
	if counts.reads != 2 || result.Code != http.StatusNotFound || strings.Contains(result.Body.String(), "linkedProjects") {
		t.Fatalf("reads=%d status=%d body=%s", counts.reads, result.Code, result.Body.String())
	}
}
