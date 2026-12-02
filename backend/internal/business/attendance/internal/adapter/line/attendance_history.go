package line

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	attendancedto "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/dto"
	attendancepolicy "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/policy"

	"github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/adapter/presentation"
	attendanceservice "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/service"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

func (b *Attendance) HistoryGroupName(ctx context.Context, group string) string {
	name := ""
	if b.GroupName != nil {
		name = b.GroupName(ctx, group)
	}
	return presentation.GroupName(group, name)
}

func historyButton(label, data string) messaging_api.FlexComponentInterface {
	return &messaging_api.FlexButton{Action: &messaging_api.PostbackAction{Label: label, Data: data}}
}

func historyResultCard(title, text string, buttons []messaging_api.FlexComponentInterface) messaging_api.MessageInterface {
	return &messaging_api.FlexMessage{AltText: title, Contents: &messaging_api.FlexBubble{
		Body: &messaging_api.FlexBox{Layout: "vertical", Contents: []messaging_api.FlexComponentInterface{
			&messaging_api.FlexText{Text: title, Weight: "bold", Wrap: true},
			&messaging_api.FlexText{Text: text, Wrap: true, Margin: "md"},
		}}, Footer: &messaging_api.FlexBox{Layout: "vertical", Contents: buttons},
	}}
}

func (b *Attendance) historyGroups(ctx context.Context, groups []string, page int) messaging_api.MessageInterface {
	const size = 5
	if page > (len(groups)-1)/size {
		page = 0
	}
	end := (page + 1) * size
	if end > len(groups) {
		end = len(groups)
	}
	columns := []messaging_api.CarouselColumn{}
	for i := page * size; i < end; i++ {
		data := url.Values{"action": {"attendance-history"}, "group": {groups[i]}}.Encode()
		columns = append(columns, messaging_api.CarouselColumn{Title: fmt.Sprintf("群組 %d", i+1), Text: b.HistoryGroupName(ctx, groups[i]), Actions: []messaging_api.ActionInterface{&messaging_api.PostbackAction{Label: "選擇群組", Data: data}}})
	}
	if page > 0 {
		columns = append(columns, messaging_api.CarouselColumn{Text: "查看更多群組", Actions: []messaging_api.ActionInterface{&messaging_api.PostbackAction{Label: "上一頁", Data: fmt.Sprintf("action=attendance-history&page=%d", page-1)}}})
	}
	if end < len(groups) {
		columns = append(columns, messaging_api.CarouselColumn{Text: "查看更多群組", Actions: []messaging_api.ActionInterface{&messaging_api.PostbackAction{Label: "下一頁", Data: fmt.Sprintf("action=attendance-history&page=%d", page+1)}}})
	}
	return &messaging_api.TemplateMessage{AltText: "選擇出勤群組", Template: &messaging_api.CarouselTemplate{Columns: columns}}
}

func (b *Attendance) historyResult(ctx context.Context, group string, report attendancedto.MonthlyReport, page int) messaging_api.MessageInterface {
	records, start := report.Records, report.Start
	zone := start.Location()
	const size = 7
	pages := (len(records) + size - 1) / size
	if pages == 0 {
		pages = 1
	}
	if page >= pages {
		page = 0
	}
	end := (page + 1) * size
	if end > len(records) {
		end = len(records)
	}
	calculated := report.Calculation
	var text strings.Builder
	fmt.Fprintf(&text, "%s｜臺灣時間\n本月暫估合計 %d小時%d分（含已確認）\n已確認工作 %d小時%d分\n出勤時數 %d小時%d分（未扣休息）\n休息待確認 %d 筆・無法計算 %d 筆\n其他異常／提醒 %d 項\n正常／加班分類待認定\n第 %d/%d 頁\n", start.Format("2006年01月"), calculated.EstimatedTotalMinutes/60, calculated.EstimatedTotalMinutes%60, calculated.ConfirmedNetMinutes/60, calculated.ConfirmedNetMinutes%60, calculated.AttendanceMinutes/60, calculated.AttendanceMinutes%60, calculated.Unconfirmed, calculated.Uncalculable, calculated.OtherNoticeCount(), page+1, pages)
	for _, r := range records[page*size : end] {
		out := "尚未下班"
		if !r.ClockOutAt.IsZero() {
			out = r.ClockOutAt.In(zone).Format("01/02 15:04")
		}
		fmt.Fprintf(&text, "\n%s 上班 %s\n下班 %s\n", r.ClockInAt.In(zone).Format("01/02"), r.ClockInAt.In(zone).Format("15:04"), out)
		work, status := attendanceservice.CalculateRecordAttendance(r)
		switch status {
		case attendanceservice.RecordInvalid:
			if work.AttendanceMinutes > 0 {
				fmt.Fprintf(&text, "出勤 %d小時%d分・", work.AttendanceMinutes/60, work.AttendanceMinutes%60)
			}
			text.WriteString("資料未完整或有異常・暫無法計算工時\n")
		case attendanceservice.RecordEstimated:
			fmt.Fprintf(&text, "出勤 %d小時%d分・暫估工時 %d小時%d分（休息待確認）\n", work.AttendanceMinutes/60, work.AttendanceMinutes%60, work.EstimatedTotalMinutes/60, work.EstimatedTotalMinutes%60)
		case attendanceservice.RecordConfirmed:
			fmt.Fprintf(&text, "出勤 %d小時%d分・已確認工時 %d小時%d分\n", work.AttendanceMinutes/60, work.AttendanceMinutes%60, work.ConfirmedNetMinutes/60, work.ConfirmedNetMinutes%60)
		}
	}
	if len(records) == 0 {
		text.WriteString("\n本月沒有出勤紀錄。")
	}
	text.WriteString("\n合計裁切本月區間；明細為完整班次。暫估合計包含已確認工時；休息確認後才扣除，非薪資結算。")
	action := func(month time.Time, p int) string {
		return url.Values{"action": {"attendance-history"}, "group": {group}, "month": {month.Format("2006-01")}, "page": {fmt.Sprint(p)}}.Encode()
	}
	buttons := []messaging_api.FlexComponentInterface{}
	if page > 0 {
		buttons = append(buttons, historyButton("上一頁", action(start, page-1)))
	}
	if page+1 < pages {
		buttons = append(buttons, historyButton("下一頁", action(start, page+1)))
	}
	buttons = append(buttons, historyButton("上個月", action(start.AddDate(0, -1, 0), 0)), historyButton("下個月", action(start.AddDate(0, 1, 0), 0)), historyButton("選擇月份", url.Values{"action": {"attendance-history"}, "group": {group}}.Encode()), historyButton("切換群組", "action=attendance-history&page=0"))
	return historyResultCard(b.HistoryGroupName(ctx, group)+"｜本人月度出勤", text.String(), buttons)
}

func (b *Attendance) historyMonths(ctx context.Context, group string, page int) messaging_api.MessageInterface {
	if page > 199 {
		page = 0
	}
	zone := b.Zone
	if zone == nil {
		zone = attendancepolicy.FixedBusinessLocation()
	}
	now := time.Now().In(zone)
	current := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, zone)
	columns := []messaging_api.CarouselColumn{}
	for i := 0; i < 6; i++ {
		month := current.AddDate(0, -page*6-i, 0)
		data := url.Values{"action": {"attendance-history"}, "group": {group}, "month": {month.Format("2006-01")}}.Encode()
		columns = append(columns, messaging_api.CarouselColumn{Text: month.Format("2006年01月"), Actions: []messaging_api.ActionInterface{&messaging_api.PostbackAction{Label: "查看紀錄", Data: data}}})
	}
	pageData := func(p int) string {
		return url.Values{"action": {"attendance-history"}, "group": {group}, "page": {fmt.Sprint(p)}}.Encode()
	}
	if page > 0 {
		columns = append(columns, messaging_api.CarouselColumn{Text: "查看更多月份", Actions: []messaging_api.ActionInterface{&messaging_api.PostbackAction{Label: "較新月份", Data: pageData(page - 1)}}})
	}
	if page < 199 {
		columns = append(columns, messaging_api.CarouselColumn{Text: "查看更多月份", Actions: []messaging_api.ActionInterface{&messaging_api.PostbackAction{Label: "更早月份", Data: pageData(page + 1)}}})
	}
	columns = append(columns, messaging_api.CarouselColumn{Text: "查詢其他出勤群組", Actions: []messaging_api.ActionInterface{&messaging_api.PostbackAction{Label: "切換群組", Data: "action=attendance-history&page=0"}}})
	return &messaging_api.TemplateMessage{AltText: b.HistoryGroupName(ctx, group) + "｜選擇月份", Template: &messaging_api.CarouselTemplate{Columns: columns}}
}
