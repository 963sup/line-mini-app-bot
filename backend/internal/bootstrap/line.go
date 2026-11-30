package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	attendanceline "github.com/963sup/line-mini-app-bot/internal/business/attendance/adapter/line"
	membershipline "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/line"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/application"
	objectline "github.com/963sup/line-mini-app-bot/internal/business/object/adapter/line"
	organizationline "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/line"
	repoline "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/line"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	summaryline "github.com/963sup/line-mini-app-bot/internal/business/summary/adapter/line"
	teamline "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/line"
	"github.com/963sup/line-mini-app-bot/internal/business/weather/adapter/cwa/forecast"
	weather "github.com/963sup/line-mini-app-bot/internal/business/weather/adapter/line/forecast"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	navigation "github.com/963sup/line-mini-app-bot/internal/transport/line/navigation"
)

func registerLINE(mux *http.ServeMux, config messagingConfig, bot *lineplatform.Messaging, appURL, endpointURL string, punches *attendanceline.Attendance, summaries *summaryline.Summary, repositories *repoline.Observer, groups *teamline.Observer, catalog *repoapp.Service, creation organizationline.Conversation, invitations *membershipapp.Service, resolveAccount func(context.Context, string) (string, error)) func(context.Context, string) string {
	if bot == nil {
		slog.Info("LINE webhook disabled: Messaging API configuration is absent")
		return nil
	}
	lookup := bot.GroupName
	var client weather.ForecastLookup
	if key := os.Getenv("CWA_API_KEY"); key != "" {
		client = &cwa.Client{APIKey: key, HTTP: &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	}
	var repositoryID func(context.Context, string) (string, error)
	if repositories != nil {
		repositoryID = func(ctx context.Context, group string) (string, error) {
			repo, err := repositories.Bindings.Repository(ctx, group)
			if errors.Is(err, repositoryentity.ErrNotFound) {
				return "", nil
			}
			return repo.ID, err
		}
	}
	dispatch := linetransport.Dispatch{ResolveAccount: resolveAccount,
		EarlyCommands: []linetransport.Handler{
			membershipline.Handler(invitations),
			organizationline.CreationHandler(creation, appURL),
			repoline.EngineeringHandler(appURL, catalog),
		},
		Observers: []linetransport.Observer{
			{Observe: groups.Observe, Failure: "space temporarily unavailable"},
			{Observe: repositories.Observe, Failure: "repository temporarily unavailable"},
		},
		Commands: []linetransport.Handler{
			summaries.Handler(),
			{Handle: summaries.Collect, Failure: "summary temporarily unavailable"},
			punches.Handler(),
			weather.Handler(client),
			objectline.Handler(appURL),
			navigation.Menu{StickerPackageID: os.Getenv("LINE_MENU_STICKER_PACKAGE_ID"), StickerID: os.Getenv("LINE_MENU_STICKER_ID"), PrivateActions: attendanceline.NavigationActions()}.Handler(appURL, endpointURL, repositoryID),
		},
	}
	if groups != nil {
		groups.GroupName = lookup
	}
	linetransport.RegisterWebhook(mux, config.channel, config.secret, bot.Reply, dispatch)
	return lookup
}
