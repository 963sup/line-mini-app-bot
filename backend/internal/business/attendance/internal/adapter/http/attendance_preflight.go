package attendancehttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	attendanceport "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/port"
	"github.com/963sup/line-mini-app-bot/internal/transport/http"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func (s *attendanceServer) PreflightAttendancePunch(w http.ResponseWriter, r *http.Request, _ publicapi.PreflightAttendancePunchParams) {
	bot, app := s.bot, s.app

	if bot == nil {
		httptransport.WriteAPIError(w, 503, "not_configured", "出勤尚未啟用。")
		return
	}
	store := bot.store
	user, _, ok := app.Authenticate(w, r)
	if !ok {
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		httptransport.WriteAPIError(w, 415, "invalid_content_type", "請使用 JSON。")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 512)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input publicapi.PunchPreflightRequest
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF || !requestIDPattern.MatchString(input.RequestId) {
		httptransport.WriteAPIError(w, 400, "invalid_input", "打卡資料無效。")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := store.ResolvePunchAttempt(ctx, input.RequestId, user, time.Now().UTC(), bot.membership)
	if errors.Is(err, attendanceport.ErrInvalidRequest) {
		httptransport.WriteAPIError(w, 403, "invalid_request", "此打卡連結已過期或不屬於本人，請回原群組重新操作。")
		return
	}
	if err != nil {
		httptransport.WriteAPIError(w, 503, "unavailable", "暫時無法確認打卡狀態，請重試或私訊查詢本人紀錄。")
		return
	}
	httptransport.WriteJSON(w, 200, bot.punchResponse(result))
}
