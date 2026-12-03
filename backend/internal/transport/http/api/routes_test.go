package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUncontractedEnterpriseOwnersRouteReturnsNotFound(t *testing.T) {
	mux := http.NewServeMux()
	RegisterEnterprises(mux, nil)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/enterprises/example/owners", nil)
	if _, pattern := mux.Handler(request); pattern != "" {
		t.Fatalf("uncontracted route registered as %q", pattern)
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("uncontracted enterprise owners route returned %d", response.Code)
	}
}
