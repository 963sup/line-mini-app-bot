package weatherhttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/business/weather/internal/domain/entity/forecast"
	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"
)

type testAuth bool

func (a testAuth) Authenticate(w http.ResponseWriter, _ *http.Request) (string, string, bool) {
	if !a {
		httptransport.WriteAPIError(w, 401, "unauthenticated", "請先登入。")
	}
	return "user", "", bool(a)
}

type testLookup struct {
	calls int
	err   error
}

func (l *testLookup) Lookup(_ context.Context, lat, lon float64, address string) (forecast.Forecast, error) {
	l.calls++
	if lat != 25 || lon != 121 || address != "" {
		return forecast.Forecast{}, errors.New("unexpected location")
	}
	start := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	return forecast.Forecast{Region: "臺北市", Description: "多雲", Nearby: true, Start: start, End: start.Add(12 * time.Hour)}, l.err
}

func TestForecastRoute(t *testing.T) {
	const valid = `{"latitude":25,"longitude":121}`
	for _, tc := range []struct {
		name, body, media string
		auth, configured  bool
		failure           error
		status, calls     int
		code              string
	}{
		{"success", valid, "application/json", true, true, nil, 200, 1, ""},
		{"anonymous", valid, "application/json", false, true, nil, 401, 0, "unauthenticated"},
		{"wrong media", valid, "text/plain", true, true, nil, 415, 0, "invalid_content_type"},
		{"missing latitude", `{"longitude":121}`, "application/json", true, true, nil, 400, 0, "invalid_input"},
		{"null longitude", `{"latitude":25,"longitude":null}`, "application/json", true, true, nil, 400, 0, "invalid_input"},
		{"out of range", `{"latitude":91,"longitude":0}`, "application/json", true, true, nil, 400, 0, "invalid_input"},
		{"unsupported position", valid, "application/json", true, true, forecast.ErrOutsideCoverage, 422, 1, "outside_coverage"},
		{"service failure", valid, "application/json", true, true, errors.New("private upstream error"), 503, 1, "forecast_unavailable"},
		{"unset key", valid, "application/json", true, false, nil, 503, 0, "not_configured"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			supplier := &testLookup{err: tc.failure}
			if tc.configured {
				Register(mux, testAuth(tc.auth), supplier)
			} else {
				Register(mux, testAuth(tc.auth), nil)
			}
			req := httptest.NewRequest("POST", "/api/v1/weather/forecasts", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.media)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != tc.status || supplier.calls != tc.calls || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status %d calls %d headers %v body %s", w.Code, supplier.calls, w.Header(), w.Body)
			}
			if tc.status == 200 {
				var result map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result) != 5 || result["region"] != "臺北市" || result["description"] != "多雲" || result["nearby"] != true || result["start"] != "2026-12-03T00:00:00Z" || result["end"] != "2026-12-03T12:00:00Z" {
					t.Fatal(result, err)
				}
			} else if !strings.Contains(w.Body.String(), tc.code) || strings.Contains(w.Body.String(), "private upstream") {
				t.Fatal(w.Body)
			}
		})
	}
}
