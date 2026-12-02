// Package weather constructs the group-location forecast handler.
package weather

import (
	"net/http"
	"time"

	cwa "github.com/963sup/line-mini-app-bot/internal/business/weather/internal/adapter/cwa/forecast"
	line "github.com/963sup/line-mini-app-bot/internal/business/weather/internal/adapter/line/forecast"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
)

// Handler uses the configured CWA key for forecasts. An empty key retains the
// LINE reply explaining that forecasts are unavailable.
func Handler(apiKey string) linetransport.Handler {
	if apiKey == "" {
		return line.Handler(nil)
	}
	return line.Handler(&cwa.Client{APIKey: apiKey, HTTP: &http.Client{
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}})
}
