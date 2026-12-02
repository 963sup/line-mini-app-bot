package bootstrap

import (
	"context"
	"fmt"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	attendancedb "github.com/963sup/line-mini-app-bot/internal/business/attendance/adapter/firestore"
	attendancehttp "github.com/963sup/line-mini-app-bot/internal/business/attendance/adapter/http"
)

type attendanceMembership func(context.Context, string, string) (bool, error)

func (m attendanceMembership) IsMember(ctx context.Context, group, actor string) (bool, error) {
	return m(ctx, group, actor)
}

func TestAttendanceLeaveAuthorityHTTP(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-attendance-http")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store := &attendancedb.Attendance{Client: db, ChannelID: db.Collection("channels").NewDoc().ID}
	const actor = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const group = "Cbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	token, err := store.CreateLeaveLaunch(ctx, group)
	if err != nil {
		t.Fatal(err)
	}
	var member bool
	var onLookup func()
	bot := attendancehttp.NewAttendance(store, time.UTC, attendanceMembership(func(_ context.Context, g, u string) (bool, error) {
		if g != group || u != actor {
			t.Fatalf("wrong lookup %q %q", g, u)
		}
		if onLookup != nil {
			onLookup()
		}
		return member, nil
	}), nil)
	mux := http.NewServeMux()
	attendancehttp.RegisterAttendanceAPI(mux, bot, repositoryTestActor(actor))
	call := func(method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/attendance/"+path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	body := fmt.Sprintf(`{"launch":%q,"requestKey":"11111111-1111-4111-8111-111111111111","kind":"personal","start":"2026-12-01T08:00:00Z","end":"2026-12-01T09:00:00Z","reason":"appointment"}`, token)
	call("POST", "leaves", body, 403)
	if rows, err := store.RecentLeaves(ctx, actor); err != nil || len(rows) != 0 {
		t.Fatalf("denial persisted leave: %+v %v", rows, err)
	}
	member = true
	call("POST", "leaves", body, 200)
	member = false
	call("POST", "leaves", body, 403)
	if got := call("GET", "leaves", "", 200); !strings.Contains(got, "appointment") {
		t.Fatal("actor lost own history after leaving")
	}
	if rows, err := store.RecentLeaves(ctx, actor); err != nil || len(rows) != 1 {
		t.Fatalf("revoked replay modified leave count: %+v %v", rows, err)
	}
	// The external lookup succeeds, then the launch expires before the Firestore replay.
	member = true
	onLookup = func() {
		ref := db.Collection("channels").Doc(store.ChannelID).Collection("leaveLaunches").Doc(firestorekey.Encode(token))
		if _, err := ref.Update(ctx, []firestore.Update{{Path: "expiresAt", Value: time.Now().Add(-time.Minute)}}); err != nil {
			t.Fatal(err)
		}
	}
	if response := call("POST", "leaves", body, 403); !strings.Contains(response, "expired_launch") {
		t.Fatal(response)
	}
	onLookup = nil
	const outsider = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	other := http.NewServeMux()
	attendancehttp.RegisterAttendanceAPI(other, bot, repositoryTestActor(outsider))
	w := httptest.NewRecorder()
	other.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/attendance/leaves", nil))
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatal("another account saw leave records", w.Code, w.Body.String())
	}
	if rows, err := store.RecentLeaves(ctx, actor); err != nil || len(rows) != 1 || rows[0].Reason != "appointment" {
		t.Fatal("expired replay changed record", rows, err)
	}
	member = false
	call("GET", "corrections/reviewer-groups", "", 403)
}
