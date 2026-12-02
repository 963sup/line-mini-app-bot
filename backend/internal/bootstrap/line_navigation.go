package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	attendancecomposition "github.com/963sup/line-mini-app-bot/internal/business/attendance/composition"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/richmenu"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

// SyncLINENavigation runs once in the deployment job, never on service startup.
func SyncLINENavigation(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, 8*time.Minute)
	defer cancel()
	auth, _, err := newMiniAppAuthenticator(os.Getenv("LINE_MINI_APP_ENV"))
	if err != nil {
		return err
	}
	config := messagingEnvironment()
	token, channel := config.token, config.channel
	if token == "" || !validChannelID(channel) {
		return errors.New("LINE navigation job requires Messaging API token and channel ID")
	}
	dir := os.Getenv("LINE_RICH_MENU_IMAGES_DIR")
	if dir == "" {
		dir = "/assets/line/richmenu"
	}
	attendance := attendancecomposition.AttendanceRichMenus(miniAppURL(auth.LIFFID()))
	if attendance == nil {
		return errors.New("LINE navigation job requires a valid MINI App URL")
	}
	var menus []richmenu.Menu
	for _, attendanceAlias := range attendancecomposition.AttendanceRichMenuAliases() {
		suffix, ok := strings.CutPrefix(attendanceAlias, "rich-menu-")
		if !ok {
			return fmt.Errorf("invalid attendance rich menu alias %q", attendanceAlias)
		}
		filename := "rich_menu_" + strings.ReplaceAll(suffix, "-", "_") + ".png"
		image, err := os.ReadFile(filepath.Join(dir, filename))
		if err != nil {
			return fmt.Errorf("read rich menu image %s: %w", attendanceAlias, err)
		}
		menus = append(menus, richmenu.Menu{Alias: attendanceAlias, Request: attendance[attendanceAlias], Image: image})
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if err := lineplatform.VerifyChannelAccessToken(ctx, client, token, channel); err != nil {
		return err
	}
	api, err := messaging_api.NewMessagingApiAPI(token, messaging_api.WithHTTPClient(client))
	if err != nil {
		return err
	}
	blob, err := messaging_api.NewMessagingApiBlobAPI(token, messaging_api.WithBlobHTTPClient(client))
	if err != nil {
		return err
	}
	allowReset := os.Getenv("LINE_RICH_MENU_RESET_ALLOWED") == "true"
	return richmenu.Sync(ctx, api, blob, menus, allowReset)
}
