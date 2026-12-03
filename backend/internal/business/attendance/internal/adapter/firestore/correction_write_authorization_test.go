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
	attendanceentity "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/entity"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	publicapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api/generated/public"
	"github.com/google/uuid"
)

func TestCorrectionWriteAuthorizationMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-correction-write-matrix")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	const applicant, reviewer, other = "applicant", "reviewer", "foreign-reviewer"
	group, foreignGroup := "C"+strings.Repeat("a", 32), "C"+strings.Repeat("b", 32)
	now := time.Now().UTC().Truncate(time.Second)
	proposal := attendanceentity.Correction{GroupID: group, Reason: "漏打卡", RestConfirmed: true, Start: now.Add(-8 * time.Hour), End: now.Add(-time.Hour)}
	newStore := func() (*firestore.DocumentRef, *Attendance) {
		root := client.Collection("channels").NewDoc()
		return root, &Attendance{Client: client, ChannelID: root.ID}
	}
	call := func(t *testing.T, bot *attendancehttp.Attendance, actor, suffix, body, key string, want int) []byte {
		t.Helper()
		mux := http.NewServeMux()
		attendancehttp.RegisterAttendanceAPI(mux, bot, correctionRequestActor(actor))
		r := httptest.NewRequest(http.MethodPost, "/api/v1/attendance/corrections"+suffix, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%q %s: got %d, want %d: %s", actor, suffix, w.Code, want, w.Body)
		}
		return w.Body.Bytes()
	}
	t.Run("submit", func(t *testing.T) {
		root, store := newStore()
		member := true
		bot := attendancehttp.NewAttendance(store, time.UTC, membershipLookup(func(_ context.Context, target, actor string) (bool, error) {
			return member && target == group && actor == applicant, nil
		}), nil)
		body := fmt.Sprintf(`{"groupId":%q,"reason":"漏打卡","start":%q,"end":%q,"restConfirmed":true}`, group, proposal.Start.Format(time.RFC3339), proposal.End.Format(time.RFC3339))
		key := uuid.NewString()
		before := correctionSnapshot(t, ctx, root, applicant, other)
		call(t, bot, applicant, "", body, "", http.StatusBadRequest)
		call(t, bot, other, "", body, key, http.StatusForbidden)
		call(t, bot, applicant, "", strings.Replace(body, group, foreignGroup, 1), key, http.StatusForbidden)
		future := strings.Replace(body, proposal.End.Format(time.RFC3339), now.Add(time.Hour).Format(time.RFC3339), 1)
		call(t, bot, applicant, "", future, key, http.StatusForbidden)
		if !maps.Equal(before, correctionSnapshot(t, ctx, root, applicant, other)) {
			t.Fatal("denied submissions changed attendance or receipts")
		}
		var accepted publicapi.CorrectionAccepted
		result := call(t, bot, applicant, "", body, key, http.StatusAccepted)
		if err := json.Unmarshal(result, &accepted); err != nil || accepted.Id == "" {
			t.Fatalf("invalid acceptance: %s (%v)", result, err)
		}
		request := root.Collection("attendanceCorrectionRequests").Doc(accepted.Id)
		receipt := store.user(applicant).Collection("attendanceCorrectionReceipts").Doc(firestorekey.Encode(key))
		stable := correctionSnapshot(t, ctx, root, applicant, other)
		if len(stable) != 2 || stable[request.Path].IsZero() || stable[receipt.Path].IsZero() {
			t.Fatalf("submission did not atomically create request and actor receipt: %v", stable)
		}
		replay := call(t, bot, applicant, "", body, key, http.StatusAccepted)
		if string(replay) != string(result) {
			t.Fatalf("replay returned a different proposal: %s", replay)
		}
		call(t, bot, applicant, "", strings.Replace(body, "漏打卡", "其他理由", 1), key, http.StatusConflict)
		member = false
		call(t, bot, applicant, "", body, key, http.StatusForbidden)
		call(t, bot, applicant, "", body, uuid.NewString(), http.StatusForbidden)
		if !maps.Equal(stable, correctionSnapshot(t, ctx, root, applicant, other)) {
			t.Fatal("replay, collision or membership loss changed state")
		}
	})
	for _, tc := range []struct {
		action, state, actor, body string
		changes                    int
	}{
		{"approve", "approved", reviewer, "", 4},
		{"reject", "rejected", reviewer, `{"reason":"請補證明"}`, 0},
		{"cancel", "cancelled", applicant, "", 0},
	} {
		t.Run(tc.action, func(t *testing.T) {
			root, store := newStore()
			bot := attendancehttp.NewAttendance(store, time.UTC, nil, nil)
			seed := func(actor string, input attendanceentity.Correction) string {
				t.Helper()
				id, err := store.ProposeCorrectionOnce(ctx, actor, uuid.NewString(), input, now)
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			id := seed(applicant, proposal)
			foreign := proposal
			foreign.GroupID = foreignGroup
			foreignID := seed(other, foreign)
			roles := root.Collection("attendanceReviewers")
			for actor, groups := range map[string][]string{applicant: {group}, reviewer: {group}, other: {foreignGroup}} {
				if _, err := roles.Doc(firestorekey.Encode(actor)).Set(ctx, map[string]any{"groups": groups}); err != nil {
					t.Fatal(err)
				}
			}
			path := "/" + id + "/" + tc.action
			proposalRef := root.Collection("attendanceCorrectionRequests").Doc(id)
			stableBefore := correctionSnapshot(t, ctx, root, applicant, reviewer, other)
			call(t, bot, other, path, tc.body, "", http.StatusForbidden)
			call(t, bot, tc.actor, "/"+foreignID+"/"+tc.action, tc.body, "", http.StatusForbidden)
			if tc.action == "cancel" {
				call(t, bot, reviewer, path, tc.body, "", http.StatusForbidden)
			} else {
				call(t, bot, applicant, path, tc.body, "", http.StatusForbidden)
			}
			if !maps.Equal(stableBefore, correctionSnapshot(t, ctx, root, applicant, reviewer, other)) {
				t.Fatal("denied decision changed attendance or evidence")
			}
			call(t, bot, tc.actor, path, tc.body, "", http.StatusOK)
			stored, err := proposalRef.Get(ctx)
			if err != nil || stored.Data()["status"] != tc.state || stored.Data()["reviewerKey"] != firestorekey.Encode(tc.actor) {
				t.Fatalf("incorrect decision: %v (%v)", stored, err)
			}
			stableAfter := correctionSnapshot(t, ctx, root, applicant, reviewer, other)
			if len(stableAfter) != len(stableBefore)+tc.changes {
				t.Fatalf("unexpected documents for %s: %v", tc.action, stableAfter)
			}
			for ref, updated := range stableBefore {
				if ref != proposalRef.Path && !stableAfter[ref].Equal(updated) {
					t.Fatalf("decision changed an unrelated document: %s", ref)
				}
			}
			if tc.action == "approve" {
				user := store.user(applicant)
				for _, ref := range []*firestore.DocumentRef{
					root.Collection("attendanceCorrections").Doc(id), user.Collection("attendance").Doc("correction-" + id),
					user.Collection("attendanceStates").Doc(firestorekey.Encode(group)), user.Collection("attendanceGroups").Doc(firestorekey.Encode(group)),
				} {
					if stableAfter[ref.Path].IsZero() {
						t.Fatalf("approval did not write %s", ref.Path)
					}
				}
			}
			call(t, bot, tc.actor, path, tc.body, "", http.StatusOK)
			if tc.action == "cancel" {
				call(t, bot, reviewer, "/"+id+"/approve", "", "", http.StatusForbidden)
			} else {
				call(t, bot, applicant, "/"+id+"/cancel", "", "", http.StatusForbidden)
				if _, err := roles.Doc(firestorekey.Encode(reviewer)).Delete(ctx); err != nil {
					t.Fatal(err)
				}
				call(t, bot, reviewer, path, tc.body, "", http.StatusForbidden)
			}
			if !maps.Equal(stableAfter, correctionSnapshot(t, ctx, root, applicant, reviewer, other)) {
				t.Fatal("replay, terminal denial or revocation changed persisted state")
			}
		})
	}
}
