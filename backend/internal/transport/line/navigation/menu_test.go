package navigation

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

func TestMiniAppDesktopDestinationValidation(t *testing.T) {
	mobile := "https://miniapp.line.me/123-test?repositories=1&repository=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	for _, endpoint := range []string{"", "http://app.example/miniapp", "javascript:alert(1)", "https://user:password@app.example/miniapp", "https://miniapp.line.me/123-test", "https://liff.line.me/123-test"} {
		action := miniAppAction(mobile, endpoint)
		if action.Uri != mobile || action.AltUri != nil {
			t.Fatal("invalid desktop URL must not replace or change mobile URL")
		}
		data, _ := json.Marshal(MiniApp(mobile, endpoint))
		if !bytes.Contains(data, []byte("此入口目前供手機")) {
			t.Fatal("missing/invalid configuration must be explicit")
		}
	}
	desktop := "https://app.example/miniapp?view=desktop"
	action := miniAppAction(mobile, desktop)
	if action.AltUri == nil || action.AltUri.Desktop != desktop || action.Uri != mobile {
		t.Fatal("configured destinations must remain exact")
	}
	message := MiniApp(mobile, desktop).(*messaging_api.TemplateMessage)
	button := message.Template.(*messaging_api.ButtonsTemplate).Actions[0].(*messaging_api.UriAction)
	if button.AltUri == nil || button.AltUri.Desktop != desktop {
		t.Fatal("Help and standalone card must share desktop routing")
	}
	if _, ok := MiniApp("", desktop).(*messaging_api.TextMessage); !ok {
		t.Fatal("missing mobile configuration must not render a broken button")
	}
}

func TestMiniAppDesktopEncodedURLLimit(t *testing.T) {
	prefix := "https://app.example/"
	atLimit := prefix + strings.Repeat("a", 10000-len(prefix))
	if miniAppAction("https://miniapp.line.me/123-test", atLimit).AltUri == nil {
		t.Fatal("documented 10000-character endpoint should be accepted")
	}
	if miniAppAction("https://miniapp.line.me/123-test", atLimit+"a").AltUri != nil {
		t.Fatal("endpoint beyond official bound must use fallback")
	}
	if miniAppAction("https://miniapp.line.me/123-test", prefix+strings.Repeat("中", 2000)).AltUri != nil {
		t.Fatal("bound applies after UTF-8 percent encoding")
	}
}

func TestMiniAppGroupRepositoryOnBothEntrances(t *testing.T) {
	const id = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const mobile = "https://miniapp.line.me/example"
	const desktop = "https://app.example.com/miniapp"
	message := MiniApp(mobile, desktop, id).(*messaging_api.TemplateMessage)
	action := message.Template.(*messaging_api.ButtonsTemplate).Actions[0].(*messaging_api.UriAction)
	const query = "?repositories=1&repository=" + id
	if action.Uri != mobile+query || action.AltUri == nil || action.AltUri.Desktop != desktop+query {
		t.Fatalf("group repository was lost between entry points: %+v", action)
	}
}

func TestJournalURLDoesNotGuessRepository(t *testing.T) {
	for _, ids := range [][]string{nil, {"invalid"}, {"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}} {
		if got := JournalURL("https://liff.line.me/example", ids...); got != "https://liff.line.me/example?journal=1&journalCompose=1" {
			t.Fatalf("unexpected journal URL: %s", got)
		}
	}
}

func TestAttendanceRichMenuArtworkLayoutAndActions(t *testing.T) {
	aliases := AttendanceRichMenuAliases()
	wantAliases := []string{"rich-menu-compact", "rich-menu-clock-in", "rich-menu-support", "rich-menu-clock-out"}
	if !slices.Equal(aliases, wantAliases) {
		t.Fatalf("attendance menu aliases do not match their actions: %v", aliases)
	}
	menus := AttendanceRichMenus("https://miniapp.line.me/example")
	compact := menus[aliases[0]]
	if !compact.Selected || compact.Size.Height != 250 || len(compact.Areas) != 2 || compact.Areas[0].Action.(*messaging_api.RichMenuSwitchAction).RichMenuAliasId != aliases[1] || compact.Areas[1].Action.(*messaging_api.UriAction).Uri != "https://miniapp.line.me/example?menu=attendance" {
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
		if !ok || app.Uri != "https://miniapp.line.me/example?menu=attendance" || menu.Areas[5].Bounds.X != 1250 || menu.Areas[5].Bounds.Y != 1326 {
			t.Fatalf("invalid MINI App exit: %+v", menu.Areas[5])
		}
	}
	if AttendanceRichMenus("") != nil {
		t.Fatal("invalid MINI App URL must not publish attendance menus")
	}
}

func TestPublishedArtworkAndSwitchEvents(t *testing.T) {
	menus := AttendanceRichMenus("https://miniapp.line.me/example")
	handler := Menu{}.Handler("", "", nil)
	for alias, menu := range menus {
		artwork, err := os.ReadFile(filepath.Join("../../../../../assets/line/richmenu", strings.ReplaceAll(alias, "-", "_")+".png"))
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

func TestPrivateFunctionMenuQuickReply(t *testing.T) {
	const app = "https://miniapp.line.me/example"
	message, ok := privateMenu(app).(*messaging_api.TextMessage)
	pages := []string{"missing-punch", "correction", "leave", "review", "repositories"}
	labels := []string{"補卡", "更正", "請假", "審核", "儲存庫"}
	if !ok || message.QuickReply == nil || len(message.QuickReply.Items) != len(pages) {
		t.Fatalf("invalid function menu: %+v", message)
	}
	for i, page := range pages {
		action, ok := message.QuickReply.Items[i].Action.(*messaging_api.UriAction)
		if !ok || action.Uri != app+"?menu="+page || action.Label != labels[i] {
			t.Fatalf("function %d link: %+v", i, message.QuickReply.Items[i].Action)
		}
	}
	if _, ok := privateMenu("").(*messaging_api.TextMessage); !ok {
		t.Fatal("missing MINI App URL must not render broken links")
	}
}
