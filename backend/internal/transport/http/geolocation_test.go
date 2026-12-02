package httptransport

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLocationDiagnosticDoesNotIssueClaims(t *testing.T) {
	mux := http.NewServeMux()
	RegisterGeolocationValidation(mux)
	for _, tc := range []struct {
		name, origin string
		age          time.Duration
		status       int
	}{
		{"public sample", "https://app.test", 0, 200},
		{"cross origin", "https://other.test", 0, 403},
		{"stale sample", "https://app.test", -time.Hour, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sample := fmt.Sprintf(`{"latitude":24.123,"longitude":122.456,"accuracyMeters":10,"capturedAt":%q}`, time.Now().Add(tc.age).UTC().Format(time.RFC3339))
			r := httptest.NewRequest("POST", "https://app.test/api/location/validate", strings.NewReader(sample))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", tc.origin)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.status || w.Header().Get("Set-Cookie") != "" || strings.Contains(w.Body.String(), "24.123") || strings.Contains(w.Body.String(), "122.456") {
				t.Fatalf("unexpected diagnostic response: %d %s", w.Code, w.Body.String())
			}
			if tc.status == 200 {
				var payload map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil || len(payload) != 2 || payload["valid"] != true || payload["receivedAt"] == nil || w.Header().Get("Cache-Control") != "no-store" {
					t.Fatalf("unexpected public projection: %s", w.Body.String())
				}
			}
		})
	}
}
