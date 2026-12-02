package firestore

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	attendancehttp "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/adapter/http"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
)

func TestPunchAuthorizationMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-punch-authorization")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	const actor, other = "employee", "other-employee"
	group, foreignGroup := "C"+strings.Repeat("a", 32), "C"+strings.Repeat("b", 32)
	var member bool
	var onLookup func()
	authority := membershipLookup(func(_ context.Context, id, user string) (bool, error) {
		if onLookup != nil {
			onLookup()
		}
		return member && id == group && user == actor, nil
	})
	setup := func() (*Attendance, *attendancehttp.Attendance) {
		store := &Attendance{Client: db, ChannelID: db.Collection("channels").NewDoc().ID}
		return store, attendancehttp.NewAttendance(store, time.UTC, authority, nil)
	}
	call := func(t *testing.T, bot *attendancehttp.Attendance, user, path, body string, want int, out any) string {
		t.Helper()
		m := http.NewServeMux()
		attendancehttp.RegisterAttendanceAPI(m, bot, recordRequestAuth{user})
		r := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		if w.Code != want || out != nil && json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatalf("%s for %q got %d want %d: %s", path, user, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	snapshot := func(t *testing.T, store *Attendance) map[string]time.Time {
		t.Helper()
		values := make(map[string]time.Time)
		collections := []*firestore.CollectionRef{store.requests(), store.launches()}
		for _, user := range []string{actor, other} {
			for _, name := range []string{"attendance", "attendanceStates", "attendanceGroups", "attendanceEvents", "attendanceRawEvents"} {
				collections = append(collections, store.user(user).Collection(name))
			}
		}
		for _, collection := range collections {
			rows, err := collection.Documents(ctx).GetAll()
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				values[row.Ref.Path] = row.UpdateTime
			}
		}
		return values
	}
	launch := func(t *testing.T, s *Attendance, target, action string) string {
		t.Helper()
		token, err := s.CreateLaunch(ctx, target, action)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	request := func(t *testing.T, s *Attendance, action string) string {
		t.Helper()
		id, err := s.ExchangeLaunch(ctx, launch(t, s, group, action), actor, group)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	t.Run("exchange", func(t *testing.T) {
		store, bot := setup()
		token := launch(t, store, group, "clock-in")
		foreign := launch(t, store, foreignGroup, "clock-in")
		body := fmt.Sprintf(`{"launch":%q}`, token)
		before := snapshot(t, store)
		member = false
		call(t, bot, actor, "launch", body, http.StatusForbidden, nil)
		member = true
		call(t, bot, "", "launch", body, http.StatusUnauthorized, nil)
		call(t, bot, other, "launch", body, http.StatusForbidden, nil)
		call(t, bot, actor, "launch", fmt.Sprintf(`{"launch":%q}`, foreign), http.StatusForbidden, nil)
		if !maps.Equal(before, snapshot(t, store)) {
			t.Fatal("denied exchange wrote a request or attendance data")
		}
		var first, replay publicapi.LaunchResponse
		call(t, bot, actor, "launch", body, http.StatusOK, &first)
		stable := snapshot(t, store)
		call(t, bot, actor, "launch", body, http.StatusOK, &replay)
		if len(stable) != len(before)+1 || first.RequestId == "" || replay.RequestId != first.RequestId {
			t.Fatalf("exchange must create exactly one user-bound request: %+v", replay)
		}
		saved, err := store.requests().Doc(first.RequestId).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var binding requestDocument
		if err := saved.DataTo(&binding); err != nil || binding.UserID != firestorekey.Encode(actor) || binding.GroupID != group {
			t.Fatalf("incorrect request binding: %+v (%v)", binding, err)
		}
		member = false
		call(t, bot, actor, "launch", body, http.StatusForbidden, nil)
		if !maps.Equal(stable, snapshot(t, store)) {
			t.Fatal("repeat or revoked exchange wrote data")
		}
		member = true
		onLookup = func() {
			if _, err := store.launches().Doc(firestorekey.Encode(token)).Update(ctx, []firestore.Update{{Path: "expiresAt", Value: time.Now().Add(-time.Minute)}}); err != nil {
				t.Fatal(err)
			}
		}
		defer func() { onLookup = nil }()
		response := call(t, bot, actor, "launch", body, http.StatusForbidden, nil)
		delete(stable, store.launches().Doc(firestorekey.Encode(token)).Path)
		current := snapshot(t, store)
		delete(current, store.launches().Doc(firestorekey.Encode(token)).Path)
		if !strings.Contains(response, "expired_launch") || !maps.Equal(stable, current) {
			t.Fatal("expiry between LINE check and transaction changed request state")
		}
	})

	t.Run("preflight", func(t *testing.T) {
		store, bot := setup()
		id := request(t, store, "clock-in")
		body := fmt.Sprintf(`{"requestId":%q}`, id)
		before := snapshot(t, store)
		member = true
		var result publicapi.PunchResponse
		call(t, bot, actor, "punches/preflight", body, http.StatusOK, &result)
		if result.Code != "needs_position" || result.Accepted {
			t.Fatalf("preflight accepted a located action: %+v", result)
		}
		call(t, bot, other, "punches/preflight", body, http.StatusForbidden, nil)
		member = false
		call(t, bot, actor, "punches/preflight", body, http.StatusForbidden, nil)
		if !maps.Equal(before, snapshot(t, store)) {
			t.Fatal("preflight wrote an accepted event, consumed its receipt or altered state")
		}
	})

	for _, tc := range []struct {
		action, code string
		steps        []string
	}{
		{"clock-in", "clocked_in", nil},
		{"clock-out", "clocked_out", []string{"clock-in"}},
		{"break-start", "break_started", []string{"clock-in"}},
		{"break-end", "break_ended", []string{"clock-in", "break-start"}},
		{"confirm-rest", "rest_confirmed", []string{"clock-in", "break-start", "break-end"}},
	} {
		t.Run(tc.action, func(t *testing.T) {
			store, bot := setup()
			start := time.Now().Add(-time.Hour)
			for index, step := range tc.steps {
				at := start.Add(time.Duration(index) * time.Minute)
				if _, err := store.Punch(ctx, group, actor, "seed-"+step, step, at, at.UnixMilli()); err != nil {
					t.Fatal(err)
				}
			}
			id := request(t, store, tc.action)
			position := func(at time.Time) string {
				return fmt.Sprintf(`{"requestId":%q,"latitude":25,"longitude":121,"accuracyMeters":5,"capturedAt":%q}`, id, at.Format(time.RFC3339Nano))
			}
			body := position(time.Now())
			before := snapshot(t, store)
			member = true
			call(t, bot, other, "punches", body, http.StatusForbidden, nil)
			call(t, bot, actor, "punches", position(start), http.StatusBadRequest, nil)
			member = false
			call(t, bot, actor, "punches", body, http.StatusForbidden, nil)
			if !maps.Equal(before, snapshot(t, store)) {
				t.Fatal("denied actor, position or membership altered records or evidence")
			}
			member = true
			var result publicapi.PunchResponse
			first := call(t, bot, actor, "punches", body, http.StatusOK, &result)
			if result.Code != tc.code || !result.Accepted {
				t.Fatalf("unexpected transition: %+v", result)
			}
			docs, err := store.user(actor).Collection("attendance").Documents(ctx).GetAll()
			if err != nil || len(docs) != 1 {
				t.Fatalf("expected one record: %v", err)
			}
			var record recordDocument
			if err := docs[0].DataTo(&record); err != nil || record.EventSequence != int64(len(tc.steps)+1) {
				t.Fatalf("unexpected stored sequence: %+v (%v)", record, err)
			}
			switch tc.action {
			case "clock-out":
				if record.ClockOutAt.IsZero() || record.IsOpen {
					t.Fatal("clock-out did not close the record")
				}
			case "break-start":
				if record.BreakStartedAt.IsZero() || record.RestConfirmed {
					t.Fatal("break start was not recorded")
				}
			case "break-end":
				if !record.BreakStartedAt.IsZero() || len(record.Breaks) != 1 {
					t.Fatal("break end did not record the interval")
				}
			case "confirm-rest":
				if !record.RestConfirmed {
					t.Fatal("rest was not confirmed")
				}
			}
			stable := snapshot(t, store)
			for _, name := range []string{"attendanceEvents", "attendanceRawEvents"} {
				ref := store.user(actor).Collection(name).Doc(firestorekey.Encode(group, id, tc.action))
				if stable[ref.Path].IsZero() {
					t.Fatalf("event and receipt did not commit together: %s", ref.Path)
				}
			}
			if replay := call(t, bot, actor, "punches", body, http.StatusOK, nil); replay != first {
				t.Fatalf("replay returned a different result: %s", replay)
			}
			member = false
			call(t, bot, actor, "punches", body, http.StatusForbidden, nil)
			if !maps.Equal(stable, snapshot(t, store)) {
				t.Fatal("repeat or revoked submission wrote new evidence")
			}
		})
	}
}
