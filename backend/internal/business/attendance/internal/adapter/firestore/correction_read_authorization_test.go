package firestore

import (
	"context"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	attendancehttp "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/adapter/http"
	attendanceentity "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
)

func TestCorrectionReadAuthorizationMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-correction-read-matrix")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	root := client.Collection("channels").NewDoc()
	store := &Attendance{Client: client, ChannelID: root.ID}
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const reviewer = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const foreign = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	group, otherGroup := "C"+strings.Repeat("a", 32), "C"+strings.Repeat("b", 32)
	now := time.Now().UTC().Truncate(time.Second)
	seed := func(actor, group string) string {
		t.Helper()
		id, err := store.ProposeCorrectionOnce(ctx, actor, uuid.NewString(), attendanceentity.Correction{
			GroupID: group, Reason: "missed punch", RestConfirmed: true, Start: now.Add(-7 * time.Hour), End: now.Add(-time.Hour),
		}, now)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	ownID := seed(owner, group)
	foreignID := seed(foreign, otherGroup)
	setReviewScope := func(actor string, groups ...string) {
		t.Helper()
		if _, err := root.Collection("attendanceReviewers").Doc(firestorekey.Encode(actor)).Set(ctx, map[string]any{"groups": groups}); err != nil {
			t.Fatal(err)
		}
	}
	setReviewScope(reviewer, group)
	setReviewScope(foreign, otherGroup)
	handlers := map[string]*http.ServeMux{}
	for _, actor := range []string{owner, reviewer, foreign} {
		mux := http.NewServeMux()
		attendancehttp.RegisterAttendanceAPI(mux, attendancehttp.NewAttendance(store, time.UTC, nil, nil), correctionRequestActor(actor))
		handlers[actor] = mux
	}
	check := func(t *testing.T, actor, path string, want int, present, absent string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/attendance/corrections"+path, nil)
		w := httptest.NewRecorder()
		handlers[actor].ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != want || present != "" && !strings.Contains(body, present) || absent != "" && strings.Contains(body, absent) {
			t.Fatalf("%s %s: %d %s", actor, path, w.Code, body)
		}
	}
	snapshot := func(t *testing.T) map[string]time.Time {
		return correctionSnapshot(t, ctx, root, owner, reviewer, foreign)
	}
	before := snapshot(t)
	t.Run("reviewer_groups", func(t *testing.T) {
		check(t, reviewer, "/reviewer-groups", 200, group, otherGroup)
		check(t, foreign, "/reviewer-groups", 200, otherGroup, group)
		check(t, owner, "/reviewer-groups", 403, "", group)
	})
	t.Run("review_details", func(t *testing.T) {
		check(t, reviewer, "/"+ownID+"/review", 200, ownID, foreignID)
		check(t, reviewer, "/"+foreignID+"/review", 403, "", foreignID)
		check(t, owner, "/"+ownID+"/review", 403, "", ownID)
	})
	setReviewScope(reviewer)
	t.Run("revoked_review", func(t *testing.T) {
		check(t, reviewer, "/reviewer-groups", 200, "[]", group)
		if _, err := root.Collection("attendanceReviewers").Doc(firestorekey.Encode(reviewer)).Delete(ctx); err != nil {
			t.Fatal(err)
		}
		check(t, reviewer, "/reviewer-groups", 403, "", group)
		check(t, reviewer, "/"+ownID+"/review", 403, "", ownID)
	})
	t.Run("personal_list", func(t *testing.T) {
		check(t, owner, "", 200, ownID, foreignID)
		check(t, foreign, "", 200, foreignID, ownID)
		check(t, reviewer, "", 200, "", ownID)
	})
	t.Run("personal_status", func(t *testing.T) {
		check(t, owner, "/"+ownID, 200, "pending", foreignID)
		check(t, owner, "/"+foreignID, 403, "", foreignID)
		check(t, reviewer, "/"+ownID, 403, "", ownID)
	})
	if !reflect.DeepEqual(before, snapshot(t)) {
		t.Fatal("correction reads changed persisted state")
	}
}

func correctionSnapshot(t *testing.T, ctx context.Context, root *firestore.DocumentRef, actors ...string) map[string]time.Time {
	t.Helper()
	versions := make(map[string]time.Time)
	collect := func(ref *firestore.CollectionRef) {
		t.Helper()
		rows, err := ref.Documents(ctx).GetAll()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			versions[row.Ref.Path] = row.UpdateTime
		}
	}
	collect(root.Collection("attendanceCorrectionRequests"))
	collect(root.Collection("attendanceCorrections"))
	for _, actor := range actors {
		user := root.Collection("users").Doc(firestorekey.Encode(actor))
		for _, collection := range []string{"attendance", "attendanceStates", "attendanceGroups", "attendanceCorrectionReceipts"} {
			collect(user.Collection(collection))
		}
	}
	return versions
}
