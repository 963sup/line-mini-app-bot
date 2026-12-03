package application

import (
	"context"

	"github.com/963sup/line-mini-app-bot/internal/business/weather/internal/domain/entity/forecast"
)

// ForecastLookup returns the current regional forecast without retaining the position.
type ForecastLookup interface {
	Lookup(context.Context, float64, float64, string) (forecast.Forecast, error)
}
