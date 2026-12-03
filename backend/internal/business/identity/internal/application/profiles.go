package application

import (
	"context"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/internal/domain"
)

// Profiles owns the current profile, its handle aliases and self-service display settings.
type Profiles interface {
	OwnProfile(context.Context, string) (domain.Profile, error)
	PublicProfile(context.Context, string, string) (domain.Profile, error)
	UpdateProfile(context.Context, string, int64, domain.Profile) error
	Preferences(context.Context, string) (domain.Preferences, error)
	UpdatePreferences(context.Context, string, int64, *string, *string) (domain.Preferences, error)
}
