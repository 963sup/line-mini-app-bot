package firestore

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	attendancehttp "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/adapter/http"
	attendanceentity "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/entity"
	attendancepolicy "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/policy"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

type recordRequestAuth struct{ actor string }

func (a recordRequestAuth) Authenticate(w http.ResponseWriter, _ *http.Request) (string, string, bool) {
	if a.actor == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return "", "", false
	}
	return a.actor, "", true
}

func TestAttendanceRecordAuthorizationMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-attendance-records-auth")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	root := client.Collection("channels").NewDoc()
	store := &Attendance{Client: client, ChannelID: root.ID}
	const owner, other = "record-owner", "another-employee"
	group, secondary, foreign := "C"+strings.Repeat("a", 32), "C"+strings.Repeat("b", 32), "C"+strings.Repeat("c", 32)
	zone := attendancepolicy.FixedBusinessLocation()
	start := time.Date(2026, time.November, 2, 2, 0, 0, 0, zone)
	for _, row := range []struct{ actor, group, id string }{
		{owner, group, "owned-first"}, {owner, group, "owned-second"}, {owner, secondary, "owned-external"},
		{other, group, "other-same-group"}, {other, foreign, "other-foreign-group"},
	} {
		user := store.user(row.actor)
		record := recordDocumentFrom(attendanceentity.Record{SchemaVersion: 3, GroupID: row.group, ClockInAt: start, ClockOutAt: start.Add(time.Hour), RestConfirmed: true})
		if _, err := user.Collection("attendance").Doc(row.id).Set(ctx, record); err != nil {
			t.Fatal(err)
		}
		if _, err := user.Collection("attendanceGroups").Doc(firestorekey.Encode(row.group)).Set(ctx, map[string]any{"groupID": row.group}); err != nil {
			t.Fatal(err)
		}
	}
	member := true
	bot := attendancehttp.NewAttendance(store, zone, membershipLookup(func(_ context.Context, target, actor string) (bool, error) {
		return member && target == group && actor == owner, nil
	}), nil)
	call := func(t *testing.T, actor, path string, want int, result any) string {
		t.Helper()
		mux := http.NewServeMux()
		attendancehttp.RegisterAttendanceAPI(mux, bot, recordRequestAuth{actor})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/attendance"+path, nil))
		if w.Code != want || result != nil && json.Unmarshal(w.Body.Bytes(), result) != nil {
			t.Fatalf("%s %s returned %d, want %d: %s", actor, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	before := correctionSnapshot(t, ctx, root, owner, other)
	month := "month=2026-11&group=" + group
	t.Run("daily_headcount", func(t *testing.T) {
		path := "/daily-headcount?group=" + group + "&date=2026-11-02"
		var result map[string]json.RawMessage
		call(t, owner, path, http.StatusOK, &result)
		if len(result) != 2 || string(result["count"]) != "2" || len(result["asOf"]) == 0 {
			t.Fatalf("headcount should deduplicate people in the Taipei date and return only count/time: %s", result)
		}
		call(t, owner, strings.Replace(path, group, foreign, 1), http.StatusForbidden, nil)
		call(t, other, path, http.StatusForbidden, nil)
		call(t, "", path, http.StatusUnauthorized, nil)
		member = false
		call(t, owner, path, http.StatusForbidden, nil)
	})
	// Historic reads depend on the account owning the record, including after LINE membership is lost.
	member = false
	t.Run("groups", func(t *testing.T) {
		var groups []publicapi.GroupItem
		call(t, owner, "/groups", http.StatusOK, &groups)
		if len(groups) != 2 || groups[0].Id == foreign || groups[1].Id == foreign || groups[0].Id == groups[1].Id {
			t.Fatalf("unexpected owner groups: %+v", groups)
		}
		var first, second publicapi.GroupPage
		call(t, owner, "/groups/page?pageSize=1", http.StatusOK, &first)
		if len(first.Items) != 1 || first.NextCursor == "" {
			t.Fatalf("missing first group page: %+v", first)
		}
		path := "/groups/page?pageSize=1&cursor=" + url.QueryEscape(first.NextCursor)
		call(t, owner, path, http.StatusOK, &second)
		if len(second.Items) != 1 || second.NextCursor != "" || second.Items[0].Id == first.Items[0].Id {
			t.Fatalf("invalid group continuation: %+v", second)
		}
		call(t, other, path, http.StatusBadRequest, nil)
		call(t, "", "/groups", http.StatusUnauthorized, nil)
		call(t, "", path, http.StatusUnauthorized, nil)
	})
	t.Run("monthly_report", func(t *testing.T) {
		path := "/monthly?" + month
		var own, another, outside publicapi.MonthlyReport
		body := call(t, owner, path, http.StatusOK, &own)
		call(t, other, path, http.StatusOK, &another)
		call(t, owner, strings.Replace(path, group, foreign, 1), http.StatusOK, &outside)
		if own.Records == nil || len(*own.Records) != 2 || another.Records == nil || len(*another.Records) != 1 || outside.Records != nil && len(*outside.Records) != 0 || strings.Contains(body, "other-same-group") {
			t.Fatalf("out-of-scope monthly report: %s", body)
		}
		call(t, "", path, http.StatusUnauthorized, nil)
	})
	t.Run("monthly_summary", func(t *testing.T) {
		path := "/monthly/summary?" + month
		var own, another, outside publicapi.MonthlySummary
		call(t, owner, path, http.StatusOK, &own)
		call(t, other, path, http.StatusOK, &another)
		call(t, owner, strings.Replace(path, group, foreign, 1), http.StatusOK, &outside)
		if own.Count != 2 || another.Count != 1 || outside.Count != 0 {
			t.Fatalf("out-of-scope summary counts: %d, %d, %d", own.Count, another.Count, outside.Count)
		}
		call(t, "", path, http.StatusUnauthorized, nil)
	})
	t.Run("records", func(t *testing.T) {
		path := "/records?" + month + "&pageSize=1"
		var first, second, outside publicapi.RecordPage
		call(t, owner, path, http.StatusOK, &first)
		if len(first.Items) != 1 || !strings.HasPrefix(first.Items[0].RecordID, "owned-") || first.NextCursor == "" {
			t.Fatalf("invalid first page: %+v", first)
		}
		continuation := path + "&cursor=" + url.QueryEscape(first.NextCursor)
		call(t, owner, continuation, http.StatusOK, &second)
		if len(second.Items) != 1 || !strings.HasPrefix(second.Items[0].RecordID, "owned-") || second.Items[0].RecordID == first.Items[0].RecordID || second.NextCursor != "" {
			t.Fatalf("invalid continuation: %+v", second)
		}
		call(t, other, continuation, http.StatusBadRequest, nil)
		call(t, owner, strings.Replace(continuation, group, secondary, 1), http.StatusBadRequest, nil)
		call(t, owner, strings.Replace(path, group, foreign, 1), http.StatusOK, &outside)
		if len(outside.Items) != 0 {
			t.Fatalf("foreign records exposed: %+v", outside)
		}
		call(t, "", path, http.StatusUnauthorized, nil)
	})
	t.Run("record_detail", func(t *testing.T) {
		path := "/records/owned-first?group=" + group
		var detail publicapi.AttendanceRecord
		body := call(t, owner, path, http.StatusOK, &detail)
		if detail.RecordID != "owned-first" || detail.GroupID != group || strings.Contains(body, "Latitude") || strings.Contains(body, "ClockInEventID") {
			t.Fatalf("invalid public detail: %s", body)
		}
		call(t, other, path, http.StatusNotFound, nil)
		call(t, owner, strings.Replace(path, group, secondary, 1), http.StatusNotFound, nil)
		call(t, "", path, http.StatusUnauthorized, nil)
	})
	if !maps.Equal(before, correctionSnapshot(t, ctx, root, owner, other)) {
		t.Fatal("personal or group reads modified attendance data")
	}
}
