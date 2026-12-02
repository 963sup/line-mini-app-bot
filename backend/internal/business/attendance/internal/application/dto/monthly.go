package dto

import (
	"time"

	attendanceentity "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/entity"
	attendanceservice "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/service"
)

type MonthlyReport struct {
	Start         time.Time
	Records       []attendanceentity.Record
	Calculation   attendanceservice.Result
	CorrectionIDs []string
}
