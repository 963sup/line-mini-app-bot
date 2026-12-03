package firestore

import (
	"context"
	"errors"
	"fmt"
	attendancehttp "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/adapter/http"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	attendancecommand "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/command"
	attendancedto "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/dto"
	attendanceport "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/application/port"
	attendanceentity "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/entity"
	attendanceservice "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/service"
	attendancevalueobject "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/valueobject"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

type correctionRequestActor string

func (a correctionRequestActor) Authenticate(http.ResponseWriter, *http.Request) (string, string, bool) {
	return string(a), "", true
}

// Never runs against a production Firestore project.
func TestAttendanceCorrectionRoundTrip(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator; integration not verified")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := firestore.NewClient(ctx, "attendance-local-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Firestore client: %v", err)
		}
	}()
	s := &Attendance{Client: client, ChannelID: fmt.Sprintf("closure-%d", time.Now().UnixNano())}
	empty, err := s.GroupsPage(ctx, "employee", "", 10)
	if err != nil || empty.QueryMode != "indexed" || len(empty.Items) != 0 {
		t.Fatalf("fresh channel: %+v %v", empty, err)
	}
	zone := time.FixedZone("Taipei", 28800)
	start := time.Date(2026, 11, 2, 9, 0, 0, 0, zone)
	if _, err := s.Punch(ctx, "group", "employee", "in", "clock-in", start, 1); err != nil {
		t.Fatal(err)
	}
	groups, err := s.Groups(ctx, "employee")
	if err != nil || len(groups) != 1 || groups[0] != "group" {
		t.Fatalf("first punch groups: %v %v", groups, err)
	}
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, zone)
	records, err := s.RecordsOverlappingMonth(ctx, "employee", "group", month)
	if err != nil || len(records) != 1 {
		t.Fatalf("records=%v err=%v", records, err)
	}
	record := records[0]
	c := attendanceentity.Correction{RecordID: record.RecordID, GroupID: "group", ExpectedEventSequence: record.EventSequence, Reason: "漏下班及確認休息", Start: start, End: start.Add(8 * time.Hour), RestConfirmed: true}
	// Long histories must not block a valid correction for the current shift.
	history := s.user("employee").Collection("attendance")
	for first := 0; first < 1001; first += 400 {
		err := client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
			for i := first; i < min(first+400, 1001); i++ {
				at := start.AddDate(0, -1, -i)
				if err := tx.Set(history.Doc(fmt.Sprintf("historical-%04d", i)), recordDocumentFrom(attendanceentity.Record{
					GroupID: "group", SchemaVersion: 3, ClockInAt: at, ClockOutAt: at.Add(time.Hour),
				})); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	key := "f6ed3cb6-5dc6-4a43-ae34-984d673299bf"
	type submission struct {
		id  string
		err error
	}
	submissions := make(chan submission, 2)
	for i := 0; i < 2; i++ {
		go func() {
			id, err := s.ProposeCorrectionOnce(ctx, "employee", key, c, start.Add(9*time.Hour))
			submissions <- submission{id, err}
		}()
	}
	first, second := <-submissions, <-submissions
	id := first.id
	if first.err != nil || second.err != nil || first.id == "" || second.id != first.id {
		t.Fatalf("concurrent submission: %+v %+v", first, second)
	}
	// Timestamp offsets and empty break representations are the same payload.
	replay := c
	replay.Start, replay.End = c.Start.UTC(), c.End.UTC()
	replay.Breaks = []attendancevalueobject.Interval{}
	if again, err := s.ProposeCorrectionOnce(ctx, "employee", key, replay, start.Add(10*time.Hour)); err != nil || again != id {
		t.Fatalf("submission replay: id=%s err=%v", again, err)
	}
	changedPayload := c
	changedPayload.Reason = "different proposal"
	if _, err := s.ProposeCorrectionOnce(ctx, "employee", key, changedPayload, start.Add(10*time.Hour)); !errors.Is(err, attendanceentity.ErrIdempotencyConflict) {
		t.Fatalf("changed payload reused key: %v", err)
	}
	if _, err := s.ProposeCorrectionOnce(ctx, "stranger", key, c, start.Add(10*time.Hour)); err == nil {
		t.Fatal("another actor replayed employee submission")
	}
	if state, err := s.CorrectionStatus(ctx, "employee", id); err != nil || state != "pending" {
		t.Fatalf("%s %v", state, err)
	}
	if _, err := s.CorrectionStatus(ctx, "stranger", id); err == nil {
		t.Fatal("other employee read correction")
	}
	roles := client.Collection("channels").Doc(s.ChannelID).Collection("attendanceReviewers")
	for _, reviewer := range []string{"reviewer", "employee"} {
		if _, err := roles.Doc(firestorekey.Encode(reviewer)).Set(ctx, map[string]any{"groups": []string{"group"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := attendancecommand.ApproveCorrection(ctx, s, "employee", id, start.Add(10*time.Hour)); err == nil {
		t.Fatal("self approval accepted")
	}
	if err := attendancecommand.ApproveCorrection(ctx, s, "reviewer", id, start.Add(10*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := attendancecommand.ApproveCorrection(ctx, s, "reviewer", id, start.Add(11*time.Hour)); err != nil {
		t.Fatal("duplicate approval", err)
	}
	// A committed submission remains replayable after approval changes revision.
	if again, err := s.ProposeCorrectionOnce(ctx, "employee", key, c, start.Add(12*time.Hour)); err != nil || again != id {
		t.Fatalf("approved submission replay: id=%s err=%v", again, err)
	}
	if state, err := s.CorrectionStatus(ctx, "employee", id); err != nil || state != "approved" {
		t.Fatalf("%s %v", state, err)
	}
	records, err = s.RecordsOverlappingMonth(ctx, "employee", "group", month)
	if err != nil {
		t.Fatal(err)
	}
	report := attendanceservice.CalculateMonthlyAttendance(records, month)
	if report.Calculation.ConfirmedNetMinutes != 480 || report.Calculation.Pending != 0 || records[0].Revision != 1 {
		t.Fatalf("%+v", report)
	}
	// A corrupt approval must fail in both status and the monthly report.
	audit := client.Collection("channels").Doc(s.ChannelID).Collection("attendanceCorrections").Doc(id)
	if _, err := audit.Update(ctx, []firestore.Update{{Path: "after.schemaVersion", Value: 2}}); err != nil {
		t.Fatal(err)
	}
	if state, err := s.CorrectionStatus(ctx, "employee", id); err != nil || state != "invalid" {
		t.Fatalf("unsupported approval schema: %s, %v", state, err)
	}
	if _, err := audit.Update(ctx, []firestore.Update{{Path: "after.schemaVersion", Value: 3}}); err != nil {
		t.Fatal(err)
	}
	if _, err := audit.Update(ctx, []firestore.Update{{Path: "proposal.reason", Value: ""}}); err != nil {
		t.Fatal(err)
	}
	if state, err := s.CorrectionStatus(ctx, "employee", id); err != nil || state != "invalid" {
		t.Fatalf("corrupt status=%s %v", state, err)
	}
	records, err = s.RecordsOverlappingMonth(ctx, "employee", "group", month)
	if err != nil {
		t.Fatal(err)
	}
	if report := attendanceservice.CalculateMonthlyAttendance(records, month); report.Calculation.ConfirmedNetMinutes != 0 || report.Calculation.Pending != 1 {
		t.Fatalf("corrupt approval counted: %+v", report)
	}
	sameTime := month.Add(10 * time.Hour)
	fixtures := map[string]attendanceentity.Record{
		"same-time-a":       {GroupID: "group", SchemaVersion: 3, ClockInAt: sameTime, ClockOutAt: sameTime.Add(time.Hour), RestConfirmed: true},
		"same-time-b":       {GroupID: "group", SchemaVersion: 3, ClockInAt: sameTime, ClockOutAt: sameTime.Add(2 * time.Hour), RestConfirmed: true},
		"same-time-c":       {GroupID: "group", SchemaVersion: 3, ClockInAt: sameTime, ClockOutAt: sameTime.Add(time.Hour), RestConfirmed: true},
		"same-time-open":    {GroupID: "group", SchemaVersion: 3, ClockInAt: sameTime},
		"cross-month":       {GroupID: "group", SchemaVersion: 3, ClockInAt: month.Add(-time.Hour), ClockOutAt: month.Add(time.Hour), RestConfirmed: true},
		"open-before-month": {GroupID: "group", SchemaVersion: 3, ClockInAt: month.Add(-2 * time.Hour)},
		"old-closed":        {GroupID: "group", SchemaVersion: 3, ClockInAt: month.AddDate(-1, 0, 0), ClockOutAt: month.AddDate(-1, 0, 0).Add(time.Hour)},
		"other-group":       {GroupID: "group-b", SchemaVersion: 3, ClockInAt: sameTime, ClockOutAt: sameTime.Add(time.Hour)},
	}
	for id, r := range fixtures {
		r.IsOpen = r.ClockOutAt.IsZero()
		if _, err := s.user("employee").Collection("attendance").Doc(id).Set(ctx, recordDocumentFrom(r)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.user("employee").Collection("attendanceGroups").Doc(firestorekey.Encode("group-b")).Set(ctx, map[string]any{"groupID": "group-b"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.user("other-employee").Collection("attendance").Doc("other-employee-shift").Set(ctx, recordDocumentFrom(fixtures["same-time-a"])); err != nil {
		t.Fatal(err)
	}
	count, err := s.DailyHeadcount(ctx, "group", month, month.AddDate(0, 0, 1))
	if err != nil || count != 2 {
		t.Fatalf("daily headcount must deduplicate shifts and isolate date and group: %d %v", count, err)
	}
	count, err = s.DailyHeadcount(ctx, "group-b", month, month.AddDate(0, 0, 1))
	if err != nil || count != 1 {
		t.Fatalf("second group headcount: %d %v", count, err)
	}
	// An unsupported ledger cannot supply totals, headcount or a recent/detail projection.
	retiredUser := "retired-schema"
	retiredRef := s.user(retiredUser).Collection("attendance").Doc("retired")
	for _, version := range []int{0, 2, 4} {
		record := fixtures["same-time-a"]
		record.SchemaVersion = version
		record.GroupID = "retired-group"
		if _, err := retiredRef.Set(ctx, recordDocumentFrom(record)); err != nil {
			t.Fatal(err)
		}
		if records, err := s.RecordsOverlappingMonth(ctx, retiredUser, record.GroupID, month); !errors.Is(err, attendanceport.ErrUnavailable) || len(records) != 0 {
			t.Fatalf("schema %d monthly: %v %v", version, records, err)
		}
		if _, err := s.Record(ctx, retiredUser, record.GroupID, retiredRef.ID); !errors.Is(err, attendanceport.ErrUnavailable) {
			t.Fatalf("schema %d detail: %v", version, err)
		}
		if _, err := s.RecentGroup(ctx, retiredUser, record.GroupID); !errors.Is(err, attendanceport.ErrUnavailable) {
			t.Fatalf("schema %d recent: %v", version, err)
		}
		if _, err := s.DailyHeadcount(ctx, record.GroupID, month, month.AddDate(0, 0, 1)); !errors.Is(err, attendanceport.ErrUnavailable) {
			t.Fatalf("schema %d headcount: %v", version, err)
		}
		if _, err := s.Record(ctx, retiredUser, "other-group", retiredRef.ID); !errors.Is(err, attendanceentity.ErrRecordNotFound) {
			t.Fatalf("out-of-scope schema disclosed: %v", err)
		}
	}
	page, err := s.GroupsPage(ctx, "employee", "", 1)
	if err != nil || page.QueryMode != "indexed" || len(page.Items) != 1 || page.Items[0] != "group" || page.NextCursor == "" {
		t.Fatalf("groups first page: %+v %v", page, err)
	}
	next, err := s.GroupsPage(ctx, "employee", page.NextCursor, 1)
	if err != nil || len(next.Items) != 1 || next.Items[0] != "group-b" || next.NextCursor != "" {
		t.Fatalf("groups next page: %+v %v", next, err)
	}
	seen := map[string]bool{}
	cursor := ""
	for {
		page, err := s.RecordsPage(ctx, "employee", "group", month, cursor, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) != 1 || seen[page.Items[0].RecordID] {
			t.Fatalf("repeated or missing record: %+v", page)
		}
		seen[page.Items[0].RecordID] = true
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if len(seen) != 7 || !seen["same-time-a"] || !seen["same-time-b"] || !seen["cross-month"] || !seen["open-before-month"] || seen["old-closed"] {
		t.Fatalf("incorrect month page set: %v", seen)
	}
	if _, err := s.RecordsPage(ctx, "another-employee", "group", month, cursor, 1); err != attendancedto.ErrInvalidCursor {
		t.Fatalf("cross-user cursor accepted: %v", err)
	}
	all, err := s.RecordsPage(ctx, "employee", "", month, "", 100)
	if err != nil || len(all.Items) != len(seen)+1 {
		t.Fatalf("cross-group records: %+v %v", all, err)
	}
	foundOtherGroup := false
	for _, record := range all.Items {
		if record.RecordID == "other-group" && record.GroupID == "group-b" {
			foundOtherGroup = true
		}
	}
	if !foundOtherGroup {
		t.Fatal("personal records did not include the second group")
	}
	if _, err := s.RecordsPage(ctx, "employee", "", month, cursor, 1); err != attendancedto.ErrInvalidCursor {
		t.Fatalf("single-group cursor accepted without a group: %v", err)
	}
	indexed, err := s.RecordsOverlappingMonth(ctx, "employee", "group", month)
	if err != nil || len(indexed) != len(seen) {
		t.Fatalf("indexed month differs from pages: %d %v", len(indexed), err)
	}
	recent, err := s.RecentGroup(ctx, "employee", "group")
	if err != nil || len(recent) != 5 {
		t.Fatalf("indexed recent: %d %v", len(recent), err)
	}
	if _, err := s.Record(ctx, "employee", "group-b", "same-time-a"); err != attendanceentity.ErrRecordNotFound {
		t.Fatalf("cross-group detail accepted: %v", err)
	}

	// Continue the same round trip with a user who has no original shift or events.
	missing := attendanceentity.Correction{GroupID: "group", Reason: "漏上班與下班，整班補登", Start: start.Add(48 * time.Hour), End: start.Add(56 * time.Hour), RestConfirmed: true}
	submittedAt := start.Add(120 * time.Hour)
	missingKey := "4d683b22-0bee-4f5d-9477-37edbe3b8c7e"
	missingID, err := s.ProposeCorrectionOnce(ctx, "missing-employee", missingKey, missing, submittedAt)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := s.ProposeCorrectionOnce(ctx, "missing-employee", missingKey, missing, submittedAt); err != nil || again != missingID {
		t.Fatalf("missing replay: %s %v", again, err)
	}
	if records, err := s.RecordsOverlappingMonth(ctx, "missing-employee", "group", month); err != nil || len(records) != 0 {
		t.Fatalf("pending request became effective: %v %v", records, err)
	}
	if err := attendancecommand.ApproveCorrection(ctx, s, "stranger", missingID, submittedAt); err == nil {
		t.Fatal("unauthorized approval")
	}
	if err := attendancecommand.ApproveCorrection(ctx, s, "reviewer", missingID, submittedAt); err != nil {
		t.Fatal(err)
	}
	if err := attendancecommand.ApproveCorrection(ctx, s, "reviewer", missingID, submittedAt); err != nil {
		t.Fatal("approval replay", err)
	}
	if err := attendancecommand.RejectCorrection(ctx, s, "reviewer", missingID, "changed mind", submittedAt); err == nil {
		t.Fatal("approved request rejected")
	}
	effective, err := s.RecordsOverlappingMonth(ctx, "missing-employee", "group", month)
	if err != nil || len(effective) != 1 || effective[0].Revision != 1 || effective[0].CorrectionID != missingID || len(effective[0].SourceEventIDs) != 0 || len(effective[0].RebuildIssues) != 0 {
		t.Fatalf("missing record evidence: %v %v", effective, err)
	}
	if got := attendanceservice.CalculateMonthlyAttendance(effective, month); got.Calculation.ConfirmedNetMinutes != 480 {
		t.Fatalf("missing month: %+v", got)
	}
	raw, err := s.user("missing-employee").Collection("attendanceRawEvents").Documents(ctx).GetAll()
	if err != nil || len(raw) != 0 {
		t.Fatal("supplement forged raw punch", err)
	}
	missing.Start, missing.End = start.Add(72*time.Hour), start.Add(80*time.Hour)
	rejectID, err := s.ProposeCorrectionOnce(ctx, "missing-employee", uuid.NewString(), missing, submittedAt)
	if err != nil {
		t.Fatal(err)
	}
	decide := func(actor, id, action, body string, want int) {
		t.Helper()
		mux := http.NewServeMux()
		attendancehttp.RegisterAttendanceAPI(mux, attendancehttp.NewAttendance(s, time.UTC, nil, nil), correctionRequestActor(actor))
		req := httptest.NewRequest("POST", "/api/v1/attendance/corrections/"+id+"/"+action, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "correction-decision")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", actor, action, w.Code, want, w.Body.String())
		}
		if want == 403 {
			if state, err := s.CorrectionStatus(ctx, "missing-employee", id); err != nil || state != "pending" {
				t.Fatalf("denied %s: state=%s err=%v", action, state, err)
			}
		}
	}
	decide("missing-employee", rejectID, "reject", `{"reason":"未提供出勤佐證"}`, 403)
	decide("reviewer", rejectID, "reject", `{"reason":"未提供出勤佐證"}`, 200)
	if err := attendancecommand.RejectCorrection(ctx, s, "reviewer", rejectID, "未提供出勤佐證", submittedAt); err != nil {
		t.Fatal("rejection replay", err)
	}
	if err := attendancecommand.ApproveCorrection(ctx, s, "reviewer", rejectID, submittedAt); err == nil {
		t.Fatal("rejected request approved")
	}
	details, err := s.CorrectionDetails(ctx, "missing-employee", rejectID, false)
	if err != nil || details.Status != "rejected" || details.DecisionReason != "未提供出勤佐證" || details.ReviewedAt.IsZero() {
		t.Fatalf("rejection evidence: %+v %v", details, err)
	}
	cancelID, err := s.ProposeCorrectionOnce(ctx, "missing-employee", uuid.NewString(), missing, submittedAt)
	if err != nil {
		t.Fatal(err)
	}
	decide("stranger", cancelID, "cancel", "", 403)
	decide("missing-employee", cancelID, "cancel", "", 200)
	if state, err := s.CorrectionStatus(ctx, "missing-employee", cancelID); err != nil || state != "cancelled" {
		t.Fatalf("cancel: %s %v", state, err)
	}
	missing.Start, missing.End = start.Add(96*time.Hour), start.Add(104*time.Hour)
	firstID, err := s.ProposeCorrectionOnce(ctx, "missing-employee", uuid.NewString(), missing, submittedAt)
	if err != nil {
		t.Fatal(err)
	}
	secondID, err := s.ProposeCorrectionOnce(ctx, "missing-employee", uuid.NewString(), missing, submittedAt)
	if err != nil {
		t.Fatal(err)
	}
	outcomes := make(chan error, 2)
	for _, id := range []string{firstID, secondID} {
		go func() { outcomes <- attendancecommand.ApproveCorrection(ctx, s, "reviewer", id, submittedAt) }()
	}
	successes := 0
	for range 2 {
		err := <-outcomes
		if err == nil {
			successes++
		} else if !errors.Is(err, attendanceentity.ErrCorrection) {
			t.Fatal(err)
		}
	}
	if successes != 1 {
		t.Fatalf("overlapping approvals succeeded %d times", successes)
	}
	ownPage, err := s.CorrectionsPage(ctx, "missing-employee", "", "", false, 2)
	if err != nil || len(ownPage.Items) != 2 || ownPage.NextCursor == "" {
		t.Fatalf("own requests: %+v %v", ownPage, err)
	}
	if _, err := s.CorrectionsPage(ctx, "stranger", "", ownPage.NextCursor, false, 2); !errors.Is(err, attendancedto.ErrInvalidCursor) {
		t.Fatal("cross-actor request cursor", err)
	}
	reviewPage, err := s.CorrectionsPage(ctx, "reviewer", "group", "", true, 100)
	if err != nil || len(reviewPage.Items) == 0 {
		t.Fatalf("review requests: %+v %v", reviewPage, err)
	}
	if _, err := s.CorrectionsPage(ctx, "stranger", "group", "", true, 20); !errors.Is(err, attendanceentity.ErrCorrection) {
		t.Fatal("unauthorized request list", err)
	}
	reviewerRole := roles.Doc(firestorekey.Encode("reviewer"))
	if _, err := reviewerRole.Set(ctx, map[string]any{"groups": []string{"group", "group-b"}}); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, group := range []string{"group", "group-b", "outside"} {
		proposal := missing
		proposal.GroupID = group
		proposal.Start, proposal.End = start.Add(120*time.Hour), start.Add(128*time.Hour)
		id, err := s.ProposeCorrectionOnce(ctx, "second-employee", uuid.NewString(), proposal, submittedAt.Add(9*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if group != "outside" {
			want[id] = true
		}
	}
	for cursor := ""; ; {
		page, err := s.CorrectionsPage(ctx, "reviewer", "", cursor, true, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range page.Items {
			if item.GroupID == "outside" || (item.Status != "pending" && item.Status != "stale") {
				t.Fatalf("unexpected review item: %+v", item)
			}
			delete(want, item.ID)
		}
		if page.NextCursor == "" {
			break
		}
		if page.NextCursor == cursor {
			t.Fatal("review cursor did not advance")
		}
		cursor = page.NextCursor
	}
	if len(want) != 0 {
		t.Fatalf("missing authorized group requests: %v", want)
	}
	if _, err := reviewerRole.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CorrectionsPage(ctx, "reviewer", "", "", true, 20); !errors.Is(err, attendanceentity.ErrCorrection) {
		t.Fatalf("revoked actor could query review list: %v", err)
	}
}

func TestLaunchExchangeIsStableAndScoped(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := firestore.NewClient(ctx, "attendance-local-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Firestore client: %v", err)
		}
	}()
	s := &Attendance{Client: client, ChannelID: fmt.Sprintf("launch-%d", time.Now().UnixNano())}
	token, err := s.CreateLaunch(ctx, "group", "clock-in")
	if err != nil {
		t.Fatal(err)
	}
	group, err := s.LaunchGroup(ctx, token)
	if err != nil || group != "group" {
		t.Fatal("launch must stay group bound")
	}
	if _, err := s.ExchangeLaunch(ctx, token, "user-a", "other-group"); !errors.Is(err, ErrExpiredLaunch) {
		t.Fatalf("exchange for a different verified group: %v", err)
	}
	first, err := s.ExchangeLaunch(ctx, token, "user-a", group)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.ExchangeLaunch(ctx, token, "user-a", group)
	if err != nil || second != first {
		t.Fatal("same user/card must reuse request")
	}
	other, err := s.ExchangeLaunch(ctx, token, "user-b", group)
	if err != nil || other == first {
		t.Fatal("each member needs separate request")
	}
	snap, err := s.requests().Doc(first).Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var request requestDocument
	if err = snap.DataTo(&request); err != nil {
		t.Fatal(err)
	}
	if request.GroupID != "group" || request.Action != "clock-in" || request.UserID != firestorekey.Encode("user-a") {
		t.Fatal("request binding changed")
	}
}

type membershipLookup func(context.Context, string, string) (bool, error)

func (lookup membershipLookup) IsMember(ctx context.Context, group, actor string) (bool, error) {
	return lookup(ctx, group, actor)
}

func TestPunchRechecksMembershipAfterLaunch(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "attendance-local-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	store := Attendance{Client: client, ChannelID: client.Collection("channels").NewDoc().ID}
	const group, actor = "group", "employee"
	token, err := store.CreateLaunch(ctx, group, "clock-in")
	if err != nil {
		t.Fatal(err)
	}
	id, err := store.ExchangeLaunch(ctx, token, actor, group)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	position := attendancevalueobject.Position{Latitude: 25, Longitude: 121, AccuracyMeters: 5, CapturedAt: now}
	for _, tc := range []struct {
		name            string
		member          bool
		lookupErr, want error
	}{
		{"revoked", false, nil, attendanceport.ErrInvalidRequest},
		{"unavailable", false, errors.New("LINE unavailable"), attendanceport.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			verify := membershipLookup(func(_ context.Context, g, u string) (bool, error) {
				calls++
				if g != group || u != actor {
					t.Fatalf("unexpected membership lookup %q %q", g, u)
				}
				return tc.member, tc.lookupErr
			})
			before, err := store.requests().Doc(id).Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = store.ResolvePunchAttempt(ctx, id, actor, now, verify); !errors.Is(err, tc.want) {
				t.Fatalf("preflight: %v", err)
			}
			if _, err = store.SubmitPunch(ctx, id, actor, position, now, verify); !errors.Is(err, tc.want) {
				t.Fatalf("submit: %v", err)
			}
			after, err := store.requests().Doc(id).Get(ctx)
			if err != nil || calls != 2 || !before.UpdateTime.Equal(after.UpdateTime) {
				t.Fatalf("request after denial: calls=%d err=%v", calls, err)
			}
			for _, collection := range []string{"attendance", "attendanceStates", "attendanceEvents", "attendanceRawEvents"} {
				rows, err := store.user(actor).Collection(collection).Documents(ctx).GetAll()
				if err != nil || len(rows) != 0 {
					t.Fatalf("%s after denial: %d rows %v", collection, len(rows), err)
				}
			}
		})
	}
	verify := membershipLookup(func(context.Context, string, string) (bool, error) { return true, nil })
	if result, err := store.SubmitPunch(ctx, id, actor, position, now, verify); err != nil || result.Code != "clocked_in" {
		t.Fatalf("allowed submit: %+v %v", result, err)
	}
}
