package weatherhttp

import (
	"errors"
	"mime"
	"net/http"

	"github.com/963sup/line-mini-app-bot/internal/business/weather/internal/application"
	"github.com/963sup/line-mini-app-bot/internal/business/weather/internal/domain/entity/forecast"
	httptransport "github.com/963sup/line-mini-app-bot/internal/transport/http"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type Authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}

type server struct {
	auth   Authenticator
	lookup application.ForecastLookup
}

func Register(mux *http.ServeMux, auth Authenticator, lookup application.ForecastLookup) {
	httpapi.RegisterWeather(mux, &server{auth: auth, lookup: lookup})
}

func (s *server) LookupWeatherForecast(w http.ResponseWriter, r *http.Request, _ publicapi.LookupWeatherForecastParams) {
	if _, _, ok := s.auth.Authenticate(w, r); !ok {
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var in publicapi.WeatherPosition
	if !httptransport.ReadJSON(w, r, &in, "位置格式無效。") {
		return
	}
	if in.Latitude == nil || in.Longitude == nil || *in.Latitude < -90 || *in.Latitude > 90 || *in.Longitude < -180 || *in.Longitude > 180 {
		httptransport.WriteAPIError(w, 400, "invalid_input", "請提供有效的經緯度。")
		return
	}
	if s.lookup == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "天氣查詢尚未設定。")
		return
	}
	f, err := s.lookup.Lookup(r.Context(), *in.Latitude, *in.Longitude, "")
	if errors.Is(err, forecast.ErrOutsideCoverage) {
		httptransport.WriteAPIError(w, 422, "outside_coverage", "此位置不在目前支援的臺灣區域預報範圍內。")
		return
	}
	if err != nil {
		httptransport.WriteAPIError(w, 503, "forecast_unavailable", "暫時無法取得有效的氣象署預報，請稍後再試。")
		return
	}
	httptransport.WriteJSON(w, 200, publicapi.WeatherForecast{Region: f.Region, Description: f.Description, Start: f.Start, End: f.End, Nearby: f.Nearby})
}
