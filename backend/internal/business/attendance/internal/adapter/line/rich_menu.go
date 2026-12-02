package line

import (
	_ "embed"
	"encoding/json"

	"github.com/963sup/line-mini-app-bot/internal/transport/line/navigation"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

//go:embed rich_menu.json
var attendanceMenuJSON []byte

var attendanceMenu = loadAttendanceMenu()

type menuPage struct {
	Alias, Label, Postback string
}

type menuLayout struct {
	Compact struct {
		Alias, Expand, Collapse string
		Height                  int64
	}
	Width, Height, TabHeight, FooterHeight  int64
	TabWidths                               []int64
	ChatBarText, PrivateLabel, MiniAppLabel string
	Pages                                   []menuPage
}

func loadAttendanceMenu() menuLayout {
	var layout menuLayout
	if err := json.Unmarshal(attendanceMenuJSON, &layout); err != nil {
		panic(err)
	}
	if layout.Width != 2500 || layout.Compact.Height < 250 || layout.Compact.Alias == "" || layout.Compact.Expand == "" || layout.Compact.Collapse == "" || layout.TabHeight <= 0 || layout.FooterHeight <= 0 ||
		layout.TabHeight+layout.FooterHeight >= layout.Height || layout.PrivateLabel == "" || layout.MiniAppLabel == "" ||
		len(layout.Pages) == 0 || len(layout.TabWidths) != len(layout.Pages) {
		panic("invalid attendance rich menu layout")
	}
	var width int64
	aliases := map[string]bool{layout.Compact.Alias: true}
	for i, page := range layout.Pages {
		if layout.TabWidths[i] <= 0 || page.Alias == "" || aliases[page.Alias] || page.Label == "" || page.Postback == "" {
			panic("invalid attendance rich menu page")
		}
		width += layout.TabWidths[i]
		aliases[page.Alias] = true
	}
	if width != layout.Width {
		panic("invalid attendance rich menu tab widths")
	}
	return layout
}

// AttendanceRichMenuAliases lists the pages in publication order, with the default first.
func AttendanceRichMenuAliases() []string {
	aliases := []string{attendanceMenu.Compact.Alias}
	for _, page := range attendanceMenu.Pages {
		aliases = append(aliases, page.Alias)
	}
	return aliases
}

func AttendanceRichMenus(appURL string) map[string]*messaging_api.RichMenuRequest {
	layout := attendanceMenu
	miniAppURL := navigation.FeatureURL(appURL, "", "")
	if miniAppURL == "" {
		return nil
	}
	menus := make(map[string]*messaging_api.RichMenuRequest, len(layout.Pages))
	footer := func(y, height int64, label, alias string) []messaging_api.RichMenuArea {
		return []messaging_api.RichMenuArea{
			{Bounds: &messaging_api.RichMenuBounds{Y: y, Width: layout.Width / 2, Height: height}, Action: &messaging_api.RichMenuSwitchAction{Label: label, RichMenuAliasId: alias, Data: "tab=" + alias}},
			{Bounds: &messaging_api.RichMenuBounds{X: layout.Width / 2, Y: y, Width: layout.Width / 2, Height: height}, Action: &messaging_api.UriAction{Label: layout.MiniAppLabel, Uri: miniAppURL}},
		}
	}
	compact := layout.Compact
	menus[compact.Alias] = &messaging_api.RichMenuRequest{Name: compact.Expand, Selected: true, ChatBarText: layout.ChatBarText, Size: &messaging_api.RichMenuSize{Width: layout.Width, Height: compact.Height}, Areas: footer(0, compact.Height, compact.Expand, layout.Pages[0].Alias)}
	for i, page := range layout.Pages {
		menu := &messaging_api.RichMenuRequest{
			Size:     &messaging_api.RichMenuSize{Width: layout.Width, Height: layout.Height},
			Selected: true, Name: "出勤：" + page.Label, ChatBarText: layout.ChatBarText,
		}
		var x int64
		for j, target := range layout.Pages {
			width := layout.TabWidths[j]
			if j == i {
				menu.Areas = append(menu.Areas, messaging_api.RichMenuArea{Bounds: &messaging_api.RichMenuBounds{X: x, Width: width, Height: layout.TabHeight}, Action: &messaging_api.PostbackAction{Label: layout.PrivateLabel, Data: "action=menu"}})
			} else {
				menu.Areas = append(menu.Areas, messaging_api.RichMenuArea{
					Bounds: &messaging_api.RichMenuBounds{X: x, Width: width, Height: layout.TabHeight},
					Action: &messaging_api.RichMenuSwitchAction{Label: target.Label, RichMenuAliasId: target.Alias, Data: "tab=" + target.Alias},
				})
			}
			x += width
		}
		footerY := layout.Height - layout.FooterHeight
		menu.Areas = append(menu.Areas,
			messaging_api.RichMenuArea{
				Bounds: &messaging_api.RichMenuBounds{Y: layout.TabHeight, Width: layout.Width, Height: footerY - layout.TabHeight},
				Action: &messaging_api.PostbackAction{Label: page.Label, Data: page.Postback},
			},
		)
		menu.Areas = append(menu.Areas, footer(footerY, layout.FooterHeight, compact.Collapse, compact.Alias)...)
		menus[page.Alias] = menu
	}
	return menus
}
