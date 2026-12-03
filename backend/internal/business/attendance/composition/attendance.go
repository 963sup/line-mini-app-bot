// Package composition assembles Attendance's HTTP and LINE entry points.
package composition

import (
	"context"
	"net/http"
	"time"
	_ "time/tzdata"

	"cloud.google.com/go/firestore"
	db "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/adapter/firestore"
	attendancehttp "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/adapter/http"
	attendanceline "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/adapter/line"
	"github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/adapter/presentation"
	"github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/policy"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/963sup/line-mini-app-bot/internal/transport/line/navigation"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

type Attendance struct {
	store db.Attendance
	zone  *time.Location
}

type Membership interface {
	IsMember(context.Context, string, string) (bool, error)
}

func New(client *firestore.Client, channel string, zone *time.Location) (*Attendance, error) {
	if zone == nil {
		var err error
		zone, err = time.LoadLocation(policy.BusinessTimeZone)
		if err != nil {
			return nil, err
		}
	}
	return &Attendance{store: db.Attendance{Client: client, ChannelID: channel}, zone: zone}, nil
}

func (a *Attendance) RegisterHTTP(mux *http.ServeMux, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}, membership Membership, lookup func(context.Context, string) string) {
	var browser *attendancehttp.Attendance
	if a != nil {
		var display func(context.Context, string) string
		if lookup != nil {
			display = func(ctx context.Context, group string) string {
				return presentation.GroupName(group, lookup(ctx, group))
			}
		}
		browser = attendancehttp.NewAttendance(&a.store, a.zone, membership, display)
	}
	attendancehttp.RegisterAttendanceAPI(mux, browser, auth)
}

func (a *Attendance) LINE(appURL string, membership Membership, groupName func(context.Context, string) string) linetransport.Handler {
	var bot *attendanceline.Attendance
	if a != nil {
		bot = &attendanceline.Attendance{Store: &a.store, Zone: a.zone, Membership: membership, AppURL: appURL, GroupName: groupName}
	}
	return bot.Handler()
}

func (a *Attendance) CreateLeaveLaunch(ctx context.Context, group string) (string, error) {
	return a.store.CreateLeaveLaunch(ctx, group)
}

func AttendanceRichMenus(appURL string) map[string]*messaging_api.RichMenuRequest {
	return attendanceline.AttendanceRichMenus(appURL)
}

func AttendanceRichMenuAliases() []string {
	return attendanceline.AttendanceRichMenuAliases()
}

func NavigationActions() []navigation.PrivateAction {
	return attendanceline.NavigationActions()
}
