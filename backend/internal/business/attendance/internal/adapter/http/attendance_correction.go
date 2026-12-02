package attendancehttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"time"

	attendancecommand "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/command"
	attendancedto "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/dto"
	attendancequery "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/query"
	attendanceentity "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/entity"
	attendancepolicy "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/policy"
	attendancevalueobject "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/valueobject"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

var correctionIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func (s *attendanceServer) ProposeAttendanceCorrection(w http.ResponseWriter, r *http.Request, params publicapi.ProposeAttendanceCorrectionParams) {
	s.correct(w, r, "", false, params.IdempotencyKey)
}

func (s *attendanceServer) ApproveAttendanceCorrection(w http.ResponseWriter, r *http.Request, id string, _ publicapi.ApproveAttendanceCorrectionParams) {
	s.correct(w, r, id, true, nil)
}

func (s *attendanceServer) correct(w http.ResponseWriter, r *http.Request, id string, approve bool, idempotencyKey *string) {
	bot, app := s.bot, s.app

	if bot == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "出勤尚未啟用。")
		return
	}
	user, name, ok := app.Authenticate(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var err error
	if approve {
		if !correctionIDPattern.MatchString(id) {
			httptransport.WriteAPIError(w, 400, "invalid_input", "申請編號無效。")
			return
		}
		err = attendancecommand.ApproveCorrection(ctx, bot.store, user, id, time.Now().UTC())
	} else {
		media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if e != nil || media != "application/json" {
			httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16384)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var body publicapi.CorrectionSubmission
		if decoder.Decode(&body) != nil {
			httptransport.WriteAPIError(w, 400, "invalid_input", "更正內容無效。")
			return
		}
		c := correctionInput(body)
		c.ApplicantName = name
		if decoder.Decode(new(any)) != io.EOF || (c.RecordID != "" && !correctionIDPattern.MatchString(c.RecordID)) || c.GroupID == "" || len(c.GroupID) > 128 || len(c.Breaks) > 100 {
			httptransport.WriteAPIError(w, 400, "invalid_input", "更正內容無效。")
			return
		}
		if c.RecordID == "" && !bot.requireGroupMember(w, ctx, c.GroupID, user) {
			return
		}
		var id string
		key := optionalString(idempotencyKey)
		if idempotencyKey == nil {
			// Existing clients remain compatible; they have no cross-request retry guarantee.
			id, err = bot.store.ProposeCorrection(ctx, user, c, time.Now().UTC())
		} else {
			if len(r.Header.Values("Idempotency-Key")) != 1 || !attendancevalueobject.ValidCorrectionKey(key) {
				httptransport.WriteAPIError(w, 400, "invalid_idempotency_key", "重試識別碼無效。")
				return
			}
			id, err = bot.store.ProposeCorrectionOnce(ctx, user, key, c, time.Now().UTC())
		}
		if err == nil {
			httptransport.WriteJSON(w, 202, publicapi.CorrectionAccepted{Id: id, Status: publicapi.Accepted})
			return
		}
	}
	if errors.Is(err, attendanceentity.ErrIdempotencyConflict) {
		httptransport.WriteAPIError(w, 409, "idempotency_conflict", "此重試識別碼已用於不同內容，請確認原申請後重新送出。")
		return
	}
	if writeCorrectionError(w, err) {
		return
	}
	httptransport.WriteJSON(w, 200, publicapi.CorrectionApproved{Status: publicapi.Approved})
}

func (s *attendanceServer) GetAttendanceMonthlyReport(w http.ResponseWriter, r *http.Request, params publicapi.GetAttendanceMonthlyReportParams) {
	bot, app := s.bot, s.app

	if bot == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "出勤尚未啟用。")
		return
	}
	user, _, ok := app.Authenticate(w, r)
	if !ok {
		return
	}
	store := bot.store
	zone := bot.zone
	if zone == nil {
		zone = attendancepolicy.FixedBusinessLocation()
	}
	month, err := time.ParseInLocation("2006-01", params.Month, zone)
	group := params.Group
	if err != nil || group == "" || len(group) > 128 {
		httptransport.WriteAPIError(w, 400, "invalid_input", "請提供群組與 YYYY-MM 月份。")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	report, err := attendancequery.ReadMonthlyReport(ctx, store, user, group, month)
	if err != nil {
		httptransport.WriteAPIError(w, 503, "unavailable", "暫時無法讀取紀錄。")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httptransport.WriteJSON(w, 200, monthlyView(report))
}

func (s *attendanceServer) ListAttendanceGroups(w http.ResponseWriter, r *http.Request) {
	bot, app := s.bot, s.app

	if bot == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "出勤尚未啟用。")
		return
	}
	user, _, ok := app.Authenticate(w, r)
	if !ok {
		return
	}
	store := bot.store
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	groups, err := store.Groups(ctx, user)
	if err != nil {
		httptransport.WriteAPIError(w, 503, "unavailable", "暫時無法查詢群組。")
		return
	}
	items := []publicapi.GroupItem{}
	for _, id := range groups {
		items = append(items, publicapi.GroupItem{Id: id, Name: bot.historyGroupName(ctx, id)})
	}
	w.Header().Set("Cache-Control", "no-store")
	httptransport.WriteJSON(w, 200, items)
}

func writeCorrectionError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, attendanceentity.ErrCorrection) {
		httptransport.WriteResourceError(w, 403, "invalid_correction", "無權限、申請已結案、時段重疊或紀錄已變動。", err, false)
	} else if errors.Is(err, attendancedto.ErrInvalidCursor) {
		httptransport.WriteResourceError(w, 400, "invalid_cursor", "分頁已失效，請重新查詢。", err, false)
	} else {
		httptransport.WriteResourceError(w, 503, "unavailable", "暫時無法處理申請，請稍後重試。", err, true)
	}
	return true
}

func (s *attendanceServer) correction(w http.ResponseWriter, r *http.Request, id string, serve func(context.Context, string)) {
	bot, app := s.bot, s.app

	if bot == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "出勤尚未啟用。")
		return
	}
	user, _, ok := app.Authenticate(w, r)
	if !ok {
		return
	}
	if id != "" && !correctionIDPattern.MatchString(id) {
		httptransport.WriteAPIError(w, 400, "invalid_input", "申請編號無效。")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	serve(ctx, user)
}

func (s *attendanceServer) GetAttendanceCorrectionStatus(w http.ResponseWriter, r *http.Request, id string) {
	s.getCorrectionDetails(w, r, id, false)
}

func (s *attendanceServer) GetAttendanceCorrectionReview(w http.ResponseWriter, r *http.Request, id string) {
	s.getCorrectionDetails(w, r, id, true)
}

func (s *attendanceServer) getCorrectionDetails(w http.ResponseWriter, r *http.Request, id string, review bool) {
	s.correction(w, r, id, func(ctx context.Context, user string) {
		bot := s.bot

		details, err := bot.store.CorrectionDetails(ctx, user, id, review)
		if writeCorrectionError(w, err) {
			return
		}
		if review {
			httptransport.WriteJSON(w, 200, correctionDetailsView(details, review))
			return
		}
		view := publicapi.CorrectionStatus{Id: details.ID, Status: publicapi.CorrectionLifecycleState(details.Status), DecisionReason: &details.DecisionReason}
		if !details.ReviewedAt.IsZero() {
			view.ReviewedAt = &details.ReviewedAt
		}
		httptransport.WriteJSON(w, 200, view)
	})
}

func (s *attendanceServer) ListAttendanceReviewerGroups(w http.ResponseWriter, r *http.Request) {
	s.correction(w, r, "", func(ctx context.Context, user string) {
		bot := s.bot

		groups, err := bot.store.ReviewerGroups(ctx, user)
		if writeCorrectionError(w, err) {
			return
		}
		items := make([]publicapi.GroupItem, 0, len(groups))
		for _, group := range groups {
			items = append(items, publicapi.GroupItem{Id: group, Name: bot.historyGroupName(ctx, group)})
		}
		httptransport.WriteJSON(w, 200, items)
	})
}

func (s *attendanceServer) ListAttendanceCorrections(w http.ResponseWriter, r *http.Request, params publicapi.ListAttendanceCorrectionsParams) {
	s.correction(w, r, "", func(ctx context.Context, user string) {
		bot := s.bot

		size, cursor, ok := attendancePageInput(w, params.PageSize, params.Cursor)
		if !ok {
			return
		}
		review := params.Scope != nil && *params.Scope == "review"
		group := optionalString(params.Group)
		if review && group != "" && !validAttendanceGroup(group) {
			httptransport.WriteAPIError(w, 400, "invalid_input", "審核群組格式不正確。")
			return
		}
		page, err := bot.store.CorrectionsPage(ctx, user, group, cursor, review, size)
		if writeCorrectionError(w, err) {
			return
		}
		items := make([]publicapi.CorrectionReview, 0, len(page.Items))
		for _, item := range page.Items {
			items = append(items, correctionDetailsView(item, review))
		}
		httptransport.WriteJSON(w, 200, publicapi.CorrectionPage{Items: items, NextCursor: page.NextCursor})
	})
}

func (s *attendanceServer) RejectAttendanceCorrection(w http.ResponseWriter, r *http.Request, id string, _ publicapi.RejectAttendanceCorrectionParams) {
	s.decideCorrection(w, r, id, "reject")
}

func (s *attendanceServer) CancelAttendanceCorrection(w http.ResponseWriter, r *http.Request, id string, _ publicapi.CancelAttendanceCorrectionParams) {
	s.decideCorrection(w, r, id, "cancel")
}

func (s *attendanceServer) decideCorrection(w http.ResponseWriter, r *http.Request, id, action string) {
	s.correction(w, r, id, func(ctx context.Context, user string) {
		bot := s.bot

		var err error
		if action == "reject" {
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
			dec.DisallowUnknownFields()
			var input publicapi.CorrectionDecision
			if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
				httptransport.WriteAPIError(w, 400, "invalid_input", "請填寫駁回理由。")
				return
			}
			err = attendancecommand.RejectCorrection(ctx, bot.store, user, id, input.Reason, time.Now().UTC())
		} else {
			err = attendancecommand.CancelCorrection(ctx, bot.store, user, id, time.Now().UTC())
		}
		if writeCorrectionError(w, err) {
			return
		}
		status := publicapi.DecisionRejected
		if action == "cancel" {
			status = publicapi.DecisionCancelled
		}
		httptransport.WriteJSON(w, 200, publicapi.CorrectionDecisionResult{Status: status})
	})
}
