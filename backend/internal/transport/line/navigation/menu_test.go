package navigation

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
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

func TestGroupEntrancesKeepInternalRepositoryIDPrivate(t *testing.T) {
	const id = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	for _, msg := range []messaging_api.MessageInterface{groupWelcome("https://example.org", "chat", id), groupMenu("https://example.org", "chat", id)} {
		payload, err := json.Marshal(msg)
		if err != nil || strings.Contains(string(payload), id) || !strings.Contains(string(payload), "group-setup") {
			t.Fatalf("public entrance contained private resource or lost context: %s %v", payload, err)
		}
	}
}

func TestPrivateFunctionMenuQuickReply(t *testing.T) {
	const app = "https://miniapp.line.me/example"
	message, ok := privateMenu(app).(*messaging_api.TextMessage)
	pages := []string{"missing-punch", "correction", "leave", "review", "repositories", "home", "enterprises", "organizations", "teams", "account"}
	labels := []string{"補卡", "更正", "請假", "審核", "儲存庫", "我的首頁", "企業", "組織", "團隊", "個人設定"}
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
