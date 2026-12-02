package line

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/963sup/line-mini-app-bot/internal/transport/line/navigation"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

func TestAttendanceRichMenuArtworkLayoutAndActions(t *testing.T) {
	aliases := AttendanceRichMenuAliases()
	wantAliases := []string{"rich-menu-compact", "rich-menu-clock-in", "rich-menu-support", "rich-menu-clock-out"}
	if !slices.Equal(aliases, wantAliases) {
		t.Fatalf("attendance menu aliases do not match their actions: %v", aliases)
	}
	menus := AttendanceRichMenus("https://miniapp.line.me/example")
	compact := menus[aliases[0]]
	if !compact.Selected || compact.Size.Height != 250 || len(compact.Areas) != 2 || compact.Areas[0].Action.(*messaging_api.RichMenuSwitchAction).RichMenuAliasId != aliases[1] || compact.Areas[1].Action.(*messaging_api.UriAction).Uri != "https://miniapp.line.me/example" {
		t.Fatal("invalid compact entry")
	}
	for i, alias := range aliases[1:] {
		menu := menus[alias]
		if menu.Size.Width != 2500 || menu.Size.Height != 1686 || len(menu.Areas) != 6 {
			t.Fatalf("invalid full-height layout for %s: %+v", alias, menu)
		}
		targets := map[string]bool{}
		for j, area := range menu.Areas[:3] {
			if i == j {
				if area.Action.(*messaging_api.PostbackAction).Data != "action=menu" {
					t.Fatal("missing Quick Reply")
				}
				continue
			}
			action, ok := area.Action.(*messaging_api.RichMenuSwitchAction)
			if !ok || action.RichMenuAliasId == alias || targets[action.RichMenuAliasId] || area.Bounds.Y != 0 || area.Bounds.Height != 360 {
				t.Fatalf("invalid attendance tab for %s: %+v", alias, area)
			}
			targets[action.RichMenuAliasId] = true
		}
		main, ok := menu.Areas[3].Action.(*messaging_api.PostbackAction)
		if !ok || main.Data != []string{"action=clock-in", "action=support", "action=clock-out"}[i] || menu.Areas[3].Bounds.Y != 360 || menu.Areas[3].Bounds.Height != 966 {
			t.Fatalf("invalid main action for %s: %+v", alias, menu.Areas[3])
		}
		functions, ok := menu.Areas[4].Action.(*messaging_api.RichMenuSwitchAction)
		if !ok || functions.RichMenuAliasId != aliases[0] || menu.Areas[4].Bounds.Y != 1326 || menu.Areas[4].Bounds.Width != 1250 {
			t.Fatalf("invalid function menu entrance: %+v", menu.Areas[4])
		}
		app, ok := menu.Areas[5].Action.(*messaging_api.UriAction)
		if !ok || app.Uri != "https://miniapp.line.me/example" || menu.Areas[5].Bounds.X != 1250 || menu.Areas[5].Bounds.Y != 1326 {
			t.Fatalf("invalid MINI App exit: %+v", menu.Areas[5])
		}
	}
	if AttendanceRichMenus("") != nil {
		t.Fatal("invalid MINI App URL must not publish attendance menus")
	}
}

func TestPublishedArtworkAndSwitchEvents(t *testing.T) {
	menus := AttendanceRichMenus("https://miniapp.line.me/example")
	handler := navigation.Menu{}.Handler("", "", nil)
	for alias, menu := range menus {
		artwork, err := os.ReadFile(filepath.Join("../../../../../../assets/line_rich_menu", strings.ReplaceAll(alias, "-", "_")+".png"))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.DecodeConfig(bytes.NewReader(artwork))
		if err != nil || len(artwork) > 1<<20 || int64(img.Width) != menu.Size.Width || int64(img.Height) != menu.Size.Height {
			t.Fatalf("invalid image for %s: %v", alias, err)
		}
		var covered int64
		for i, area := range menu.Areas {
			b := area.Bounds
			if b.Width <= 0 || b.Height <= 0 || b.X < 0 || b.Y < 0 || b.X+b.Width > menu.Size.Width || b.Y+b.Height > menu.Size.Height {
				t.Fatalf("invalid bounds %s: %+v", alias, b)
			}
			for _, previous := range menu.Areas[:i] {
				p := previous.Bounds
				if b.X < p.X+p.Width && p.X < b.X+b.Width && b.Y < p.Y+p.Height && p.Y < b.Y+b.Height {
					t.Fatalf("overlapping bounds on %s", alias)
				}
			}
			covered += b.Width * b.Height
			if action, ok := area.Action.(*messaging_api.RichMenuSwitchAction); ok {
				if menus[action.RichMenuAliasId] == nil {
					t.Fatalf("missing target %s", action.RichMenuAliasId)
				}
				event := webhook.PostbackEvent{Mode: "active", ReplyToken: "reply", Source: webhook.UserSource{UserId: "user"}, Postback: &webhook.PostbackContent{Data: action.Data}}
				reply, handled, err := handler.Handle(t.Context(), event)
				if err != nil || handled || reply.Message != nil {
					t.Fatalf("unexpected switch dispatch: %s", action.Data)
				}
			}
		}
		if covered != menu.Size.Width*menu.Size.Height {
			t.Fatalf("incomplete touch coverage on %s", alias)
		}
	}
}
