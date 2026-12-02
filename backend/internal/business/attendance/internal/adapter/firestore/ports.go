package firestore

import (
	"context"
	attendanceport "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/port"
	"time"

	attendancedto "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/dto"
	attendancevalueobject "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/valueobject"
)

func (s *Attendance) Punch(ctx context.Context, group, user, event, action string, now time.Time, eventTime int64) (attendancedto.PunchResult, error) {
	result, err := s.executePunch(ctx, punchCommand{GroupID: group, UserID: user, EventID: event, Action: action, ReceivedAt: now, EventTimeMillis: eventTime, Mode: recordPunch})
	return result, translateError(err, nil)
}

func (s *Attendance) SubmitPunch(ctx context.Context, id, user string, position attendancevalueobject.Position, now time.Time, membership attendanceport.Membership) (attendancedto.PunchResult, error) {
	result, err := s.executePunchRequest(ctx, membership, punchCommand{RequestID: id, UserID: user, Position: &position, ReceivedAt: now, Mode: recordPunch})
	return result, translateError(err, nil)
}

func (s *Attendance) ResolvePunchAttempt(ctx context.Context, id, user string, now time.Time, membership attendanceport.Membership) (attendancedto.PunchResult, error) {
	result, err := s.executePunchRequest(ctx, membership, punchCommand{RequestID: id, UserID: user, ReceivedAt: now, Mode: resolvePunch})
	return result, translateError(err, nil)
}
