package bootstrap

import (
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"

	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"

	attendancecomposition "github.com/963sup/line-mini-app-bot/internal/business/attendance/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	objectcomposition "github.com/963sup/line-mini-app-bot/internal/business/object/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"

	summarycomposition "github.com/963sup/line-mini-app-bot/internal/business/summary/composition"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
	weather "github.com/963sup/line-mini-app-bot/internal/business/weather/composition"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	navigation "github.com/963sup/line-mini-app-bot/internal/transport/line/navigation"
)

func registerLINE(mux *http.ServeMux, config messagingConfig, bot *lineplatform.Messaging, appURL, endpointURL string, punches linetransport.Handler, summaries *summarycomposition.Summary, repositories *repocomposition.Repositories, groups *teamcomposition.Observations, creation *orgcomposition.Organization, invitations *membershipdb.Invitations, resolveAccount func(context.Context, string) (string, error)) func(context.Context, string) string {
	if bot == nil {
		slog.Info("LINE webhook disabled: Messaging API configuration is absent")
		return nil
	}
	lookup := bot.GroupName
	var repositoryID func(context.Context, string) (string, error)
	if repositories != nil {
		repositoryID = repositories.LinkedRepositoryID
	}
	dispatch := linetransport.Dispatch{
		ResolveAccount: resolveAccount,
		EarlyCommands: []linetransport.Handler{
			membershipdb.LINEHandler(invitations),
			orgcomposition.CreationHandler(creation, appURL),
			repositories.EngineeringHandler(appURL),
		},
		Observers: []linetransport.Observer{
			groups.LINEObserver(lookup),
			repositories.LINEObserver(),
		},
		Commands: []linetransport.Handler{
			summaries.Handler(),
			summaries.Collector(),
			punches,
			weather.Handler(os.Getenv("CWA_API_KEY")),
			objectcomposition.LINEHandler(appURL),
			navigation.Menu{StickerPackageID: os.Getenv("LINE_MENU_STICKER_PACKAGE_ID"), StickerID: os.Getenv("LINE_MENU_STICKER_ID"), PrivateActions: attendancecomposition.NavigationActions()}.Handler(appURL, endpointURL, repositoryID),
		},
	}
	linetransport.RegisterWebhook(mux, config.channel, config.secret, bot.Reply, dispatch)
	return lookup
}

type messagingConfig struct{ channel, secret, token string }

func messagingEnvironment() messagingConfig {
	return messagingConfig{
		channel: os.Getenv("LINE_MESSAGING_API_CHANNEL_ID"),
		secret:  os.Getenv("LINE_MESSAGING_API_CHANNEL_SECRET"),
		token:   os.Getenv("LINE_MESSAGING_API_CHANNEL_ACCESS_TOKEN"),
	}
}

func (c messagingConfig) validate() error {
	if c == (messagingConfig{}) {
		return nil
	}
	for _, item := range []struct{ name, value string }{
		{"LINE_MESSAGING_API_CHANNEL_ID", c.channel},
		{"LINE_MESSAGING_API_CHANNEL_SECRET", c.secret},
		{"LINE_MESSAGING_API_CHANNEL_ACCESS_TOKEN", c.token},
	} {
		if strings.TrimSpace(item.value) == "" {
			return fmt.Errorf("missing configuration: %s", item.name)
		}
	}
	if !validChannelID(c.channel) {
		return errors.New("LINE_MESSAGING_API_CHANNEL_ID must contain only digits")
	}
	return nil
}

func validChannelID(id string) bool {
	return id != "" && strings.Trim(id, "0123456789") == ""
}
