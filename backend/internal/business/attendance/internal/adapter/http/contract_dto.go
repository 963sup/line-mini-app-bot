package attendancehttp

import (
	attendancedto "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/dto"
	attendanceentity "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/entity"
	attendanceservice "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/service"
	attendancevalueobject "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/valueobject"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func intervalViews(source []attendancevalueobject.Interval) []publicapi.Interval {
	if source == nil {
		return nil
	}
	result := make([]publicapi.Interval, len(source))
	for i, v := range source {
		result[i] = publicapi.Interval{Start: v.Start, End: v.End}
	}
	return result
}

func calculationView(source attendanceservice.Result) publicapi.Calculation {
	intervals := intervalViews(source.Intervals)
	var issues []publicapi.CalculationIssue
	if source.Issues != nil {
		issues = make([]publicapi.CalculationIssue, len(source.Issues))
		for i, v := range source.Issues {
			issues[i] = publicapi.CalculationIssue{SessionID: v.SessionID, Code: v.Code}
		}
	}
	return publicapi.Calculation{AttendanceMinutes: &source.AttendanceMinutes, EstimatedMinutes: &source.EstimatedTotalMinutes, Unconfirmed: pointerInt64(source.Unconfirmed), Uncalculable: pointerInt64(source.Uncalculable), Duration: int64(source.Duration), EventIDs: &source.EventIDs, Intervals: &intervals, Issues: &issues, Minutes: source.ConfirmedNetMinutes, Pending: int64(source.Pending), Version: source.Version}
}

func optionalValue[T any](p *T) T {
	if p != nil {
		return *p
	}
	var zero T
	return zero
}

func correctionInput(source publicapi.CorrectionSubmission) attendanceentity.Correction {
	var breaks []attendancevalueobject.Interval
	if source.Breaks != nil && *source.Breaks != nil {
		breaks = make([]attendancevalueobject.Interval, len(*source.Breaks))
		for i, v := range *source.Breaks {
			breaks[i] = attendancevalueobject.Interval{Start: v.Start, End: v.End}
		}
	}
	return attendanceentity.Correction{ID: optionalValue(source.Id), GroupID: source.GroupId, RecordID: optionalValue(source.RecordId), ExpectedEventSequence: optionalValue(source.ExpectedEventSequence), ExpectedRevision: optionalValue(source.ExpectedRevision), Reason: optionalValue(source.Reason), Start: optionalValue(source.Start), End: optionalValue(source.End), Breaks: breaks, RestConfirmed: optionalValue(source.RestConfirmed)}
}

func correctionView(source attendanceentity.Correction) publicapi.CorrectionReview {
	breaks := intervalViews(source.Breaks)
	return publicapi.CorrectionReview{Id: source.ID, GroupId: source.GroupID, RecordId: source.RecordID, ExpectedEventSequence: source.ExpectedEventSequence, ExpectedRevision: source.ExpectedRevision, Reason: source.Reason, Start: source.Start, End: source.End, Breaks: &breaks, RestConfirmed: source.RestConfirmed}
}

func positionView(source *attendancevalueobject.Position) *publicapi.NullablePosition {
	if source == nil {
		return nil
	}
	return &publicapi.NullablePosition{Latitude: source.Latitude, Longitude: source.Longitude, AccuracyMeters: source.AccuracyMeters, CapturedAt: source.CapturedAt}
}

func legacyRecordView(source attendanceentity.Record) publicapi.StoredRecord {
	view := recordView(source)
	return publicapi.StoredRecord{BreakStartedAt: view.BreakStartedAt, Breaks: view.Breaks, ClockInAt: view.ClockInAt, ClockOutAt: view.ClockOutAt, EventSequence: view.EventSequence, GroupID: view.GroupID, RebuildIssues: view.RebuildIssues, RecordID: view.RecordID, RestConfirmed: view.RestConfirmed, Revision: view.Revision, CorrectionID: source.CorrectionID, LastAppliedAt: source.LastAppliedAt, SourceEventIDs: &source.SourceEventIDs, SchemaVersion: int64(source.SchemaVersion), ClockInPosition: positionView(source.ClockInPosition), ClockOutPosition: positionView(source.ClockOutPosition)}
}

func monthlyView(source attendancedto.MonthlyReport) publicapi.MonthlyReport {
	var records []publicapi.StoredRecord
	if source.Records != nil {
		records = make([]publicapi.StoredRecord, len(source.Records))
		for i, v := range source.Records {
			records[i] = legacyRecordView(v)
		}
	}
	return publicapi.MonthlyReport{Start: source.Start, Records: &records, Calculation: calculationView(source.Calculation), CorrectionIDs: &source.CorrectionIDs}
}

func pointerInt64(value int) *int64 { converted := int64(value); return &converted }

func correctionDetailsView(source attendancedto.CorrectionDetails, review bool) publicapi.CorrectionReview {
	view := correctionView(source.Correction)
	pending := source.Status == "pending"
	undecided := pending || source.Status == "stale"
	view.CanApprove = review && pending
	view.CanReject = review && undecided
	view.CanCancel = !review && undecided
	view.ApplicantName = &source.ApplicantName
	state := publicapi.CorrectionLifecycleState(source.Status)
	view.Status, view.DecisionReason, view.NewRecord = &state, &source.DecisionReason, &source.NewRecord
	if !source.CreatedAt.IsZero() {
		view.CreatedAt = &source.CreatedAt
	}
	if !source.ReviewedAt.IsZero() {
		view.ReviewedAt = &source.ReviewedAt
	}
	if source.Before != nil {
		before := recordView(*source.Before)
		view.Before = &before
	}
	return view
}
