package line

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	attendancedto "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/dto"
	attendanceport "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/port"
	attendanceentity "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/entity"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type attendanceStub struct {
	attendanceport.LeaveStore
	attendanceport.LaunchStore
	attendanceport.BoardStore
	calls              int
	err                error
	group, user, event string
	action             string
	queriedUser        string
	queriedGroup       string
	groups             []string
	records            []attendanceentity.Record
	punchCalls         int
}

func (s *attendanceStub) Groups(_ context.Context, user string) ([]string, error) {
	s.queriedUser = user
	return s.groups, s.err
}

func (s *attendanceStub) RecentGroup(_ context.Context, user, group string) ([]attendanceentity.Record, error) {
	s.queriedUser = user
	s.queriedGroup = group
	return nil, s.err
}

func (s *attendanceStub) Punch(_ context.Context, group, user, event, action string, now time.Time, _ int64) (attendancedto.PunchResult, error) {
	s.punchCalls++
	s.calls++
	s.group, s.user, s.event = group, user, event
	s.action = action
	return attendancedto.PunchResult{Code: "clocked_in", Record: attendanceentity.Record{ClockInAt: now}}, s.err
}

func (s *attendanceStub) Recent(_ context.Context, user string) ([]attendanceentity.Record, error) {
	s.queriedUser = user
	return s.records, s.err
}

func TestAttendanceRecordsText(t *testing.T) {
	zone, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		records []attendanceentity.Record
		want    string
	}{
		{"empty", nil, "目前沒有出勤紀錄。"},
		{"active shift", []attendanceentity.Record{{GroupID: "g", ClockInAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)}}, "本人最近出勤紀錄（最多五筆）：\n群組 g\n上班 2026-01-02 08:00:00\n下班 尚未下班"},
		{"completed shift", []attendanceentity.Record{{GroupID: "g", ClockInAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), ClockOutAt: time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)}}, "本人最近出勤紀錄（最多五筆）：\n群組 g\n上班 2026-01-02 08:00:00\n下班 2026-01-02 17:00:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &attendanceStub{records: tc.records}
			b := &Attendance{Store: s, Zone: zone}
			if got := b.recordsText(tc.records); got != tc.want {
				t.Fatalf("recordsText() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOldActionPostbacksAreIgnored(t *testing.T) {
	b := &Attendance{Store: &attendanceStub{}, AppURL: "https://liff.line.me/test"}
	for _, action := range []string{"clock-in", "clock-out", "break-start", "break-end", "confirm-rest"} {
		e := webhook.PostbackEvent{Mode: "active", ReplyToken: "reply", Source: webhook.GroupSource{GroupId: "group", UserId: "actor"}, Postback: &webhook.PostbackContent{Data: "action=" + action}}
		reply, handled, err := b.Reply(context.Background(), e)
		if err != nil || handled || reply.Message != nil {
			t.Fatalf("old postback %s must be ignored", action)
		}
	}
}

func TestAttendanceHistoryUsesDirectActor(t *testing.T) {
	s := &attendanceStub{groups: []string{"group-a", "group-b"}}
	b := &Attendance{Store: s}
	e := webhook.MessageEvent{Mode: "active", ReplyToken: "reply", Source: webhook.UserSource{UserId: "actor"}, Message: webhook.TextMessageContent{Text: "出勤紀錄"}}
	_, handled, err := b.Reply(context.Background(), e)
	if err != nil || !handled || s.queriedUser != "actor" || s.calls != 0 {
		t.Fatal("history must read only the direct actor without approval")
	}
	e.Message = webhook.TextMessageContent{Text: "出勤紀錄 2"}
	_, handled, err = b.Reply(context.Background(), e)
	if err != nil || !handled || s.queriedGroup != "" || s.queriedUser != "actor" || s.calls != 0 {
		t.Fatal("history must stay in selected group and direct actor")
	}
}

func TestAttendanceWebhookRejectsUnsignedRequest(t *testing.T) {
	s := &attendanceStub{}
	b := &Attendance{Store: s}
	r := httptest.NewRequest(http.MethodPost, "/webhooks/line/123", strings.NewReader(`{"events":[]}`))
	w := httptest.NewRecorder()
	linetransport.WebhookHandler("secret", nil, linetransport.Dispatch{ResolveAccount: func(context.Context, string) (string, error) { return "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", nil }, Commands: []linetransport.Handler{{Handle: b.Reply, Failure: "attendance unavailable"}}})(w, r)
	if w.Code != http.StatusUnauthorized || s.calls != 0 {
		t.Fatalf("status=%d calls=%d", w.Code, s.calls)
	}
}

func TestHistorySingleGroupAndPostbackAuthorization(t *testing.T) {
	s := &attendanceStub{groups: []string{"group-a"}}
	b := &Attendance{Store: s}
	e := webhook.MessageEvent{Mode: "active", ReplyToken: "reply", Source: webhook.UserSource{UserId: "actor"}, Message: webhook.TextMessageContent{Text: "出勤紀錄"}}
	reply, handled, err := b.Reply(context.Background(), e)
	if err != nil || !handled || s.queriedGroup != "" {
		t.Fatalf("single group: %v %v %s", err, handled, s.queriedGroup)
	}
	message, ok := reply.Message.(*messaging_api.TemplateMessage)
	if !ok {
		t.Fatal("expected month selection template")
	}
	if _, ok := message.Template.(*messaging_api.CarouselTemplate); !ok {
		t.Fatal("expected month selection carousel")
	}
	for _, group := range []string{"group-a", "forbidden"} {
		s.queriedGroup = ""
		p := webhook.PostbackEvent{Mode: "active", ReplyToken: "reply", Source: webhook.UserSource{UserId: "actor"}, Postback: &webhook.PostbackContent{Data: "action=attendance-history&month=2026-11&group=" + group}}
		_, handled, err = b.Reply(context.Background(), p)
		if err != nil || !handled {
			t.Fatalf("postback %s: %v", group, err)
		}
		if group == "forbidden" && s.queriedGroup != "" {
			t.Fatal("queried unauthorized group")
		}
		if group == "group-a" && s.queriedGroup != group {
			t.Fatal("did not query selected group")
		}
	}
}

func (s *attendanceStub) RecordsOverlappingMonth(_ context.Context, user, group string, _ time.Time) ([]attendanceentity.Record, error) {
	s.queriedUser = user
	s.queriedGroup = group
	return s.records, s.err
}

type boardMembership struct {
	allowed bool
	err     error
}

func (m boardMembership) IsMember(_ context.Context, group, user string) (bool, error) {
	if group != "group" || user != "actor" {
		return false, attendanceport.ErrInvalidRequest
	}
	return m.allowed, m.err
}

type recordingBoard struct {
	attendanceStub
	reads int
}

func (b *recordingBoard) GroupBoard(_ context.Context, _ string, _, _ time.Time) (attendancedto.Board, error) {
	b.reads++
	return attendancedto.Board{}, nil
}
func TestBoardRequiresCurrentGroupMembership(t *testing.T) {
	e := webhook.MessageEvent{Mode: "active", ReplyToken: "reply", Source: webhook.GroupSource{GroupId: "group", UserId: "actor"}, Message: webhook.TextMessageContent{Text: "出勤"}}
	for _, tc := range []struct {
		name            string
		membership      attendanceport.Membership
		allowed, failed bool
	}{
		{"current", boardMembership{allowed: true}, true, false}, {"left", boardMembership{}, false, false}, {"unavailable", boardMembership{err: attendanceport.ErrUnavailable}, false, true}, {"unconfigured", nil, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &recordingBoard{}
			bot := Attendance{Store: store, Membership: tc.membership}
			reply, handled, err := bot.Handler().Handle(t.Context(), e)
			if !handled || (err != nil) != tc.failed || (store.reads == 1) != tc.allowed || (reply.Message != nil) != tc.allowed {
				t.Fatalf("handled=%v err=%v reads=%d reply=%+v", handled, err, store.reads, reply)
			}
		})
	}
}
