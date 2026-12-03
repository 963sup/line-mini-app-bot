// Package composition connects the CWA regional forecast to LINE and the MINI App.
package composition

import (
	"net/http"
	"time"

	cwa "github.com/963sup/line-mini-app-bot/internal/business/weather/internal/adapter/cwa/forecast"
	weatherhttp "github.com/963sup/line-mini-app-bot/internal/business/weather/internal/adapter/http"
	line "github.com/963sup/line-mini-app-bot/internal/business/weather/internal/adapter/line/forecast"
	"github.com/963sup/line-mini-app-bot/internal/business/weather/internal/application"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
)

// Handler uses the configured CWA key for forecasts. An empty key retains the
// LINE reply explaining that forecasts are unavailable.
func Handler(apiKey string) linetransport.Handler {
	return line.Handler(forecastLookup(apiKey))
}

func RegisterHTTP(mux *http.ServeMux, auth weatherhttp.Authenticator, apiKey string) {
	weatherhttp.Register(mux, auth, forecastLookup(apiKey))
}

func forecastLookup(apiKey string) application.ForecastLookup {
	if apiKey == "" {
		return nil
	}
	return &cwa.Client{APIKey: apiKey, HTTP: &http.Client{
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}
