package attendancehttp

import (
	"context"
	"net/http"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/adapter/presentation"
	attendanceport "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/port"
)

// Attendance contains the dependencies needed by browser attendance handlers.
type Attendance struct {
	membership attendanceport.Membership
	store      Backend
	zone       *time.Location
	groupName  func(context.Context, string) string
}

// Backend is the complete driven-port contract required by the attendance HTTP adapter.
// Individual application use cases continue to receive their narrow ports.
type Backend interface {
	attendanceport.Store
	attendanceport.GroupHistoryReader
	attendanceport.LeaveStore
	attendanceport.DailyHeadcountReader
	attendanceport.RecordQueries
	attendanceport.CorrectionSubmitter
	attendanceport.IdempotentCorrectionStore
	attendanceport.CorrectionReader
	attendanceport.ReviewerGroupReader
	attendanceport.CorrectionPageReader
	attendanceport.CorrectionReviewRunner
	attendanceport.PunchSubmitter
	attendanceport.PunchResolver
	attendanceport.LaunchStore
}

func NewAttendance(store Backend, zone *time.Location, membership attendanceport.Membership, groupName func(context.Context, string) string) *Attendance {
	return &Attendance{membership: membership, store: store, zone: zone, groupName: groupName}
}

func (b *Attendance) format(t time.Time) string { return t.In(b.zone).Format("2006-01-02 15:04:05") }

func (b *Attendance) historyGroupName(ctx context.Context, group string) string {
	if b.groupName != nil {
		return b.groupName(ctx, group)
	}
	return presentation.GroupName(group, "")
}

type Authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}
