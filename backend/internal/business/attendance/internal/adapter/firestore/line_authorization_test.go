package firestore

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	attendanceline "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/adapter/line"
	attendancepolicy "github.com/963sup/line-mini-app-bot/internal/business/attendance/internal/domain/policy"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

func TestAttendanceLINEAuthorizationMatrix(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-attendance-line-auth")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	const secret = "attendance-local-test"
	const actor, peer = "employee-private-identifier", "another-private-identifier"
	group, foreignGroup := "C"+strings.Repeat("a", 32), "C"+strings.Repeat("b", 32)
	actorSubject, peerSubject := "U"+strings.Repeat("a", 32), "U"+strings.Repeat("b", 32)
	var active, member bool
	var response string
	setup := func() (*Attendance, http.HandlerFunc) {
		active, member = true, true
		store := &Attendance{Client: db, ChannelID: db.Collection("channels").NewDoc().ID}
		bot := &attendanceline.Attendance{Store: store, Zone: attendancepolicy.FixedBusinessLocation(), AppURL: "https://miniapp.line.me/test", Membership: membershipLookup(func(_ context.Context, room, user string) (bool, error) {
			return member && room == group && (user == actor || user == peer), nil
		})}
		handler := linetransport.WebhookHandler(secret, func(_ context.Context, _ string, message messaging_api.MessageInterface) error {
			body, err := json.Marshal(message)
			response = string(body)
			return err
		}, linetransport.Dispatch{Commands: []linetransport.Handler{bot.Handler()}, ResolveAccount: func(_ context.Context, subject string) (string, error) {
			if active && subject == actorSubject {
				return actor, nil
			}
			if active && subject == peerSubject {
				return peer, nil
			}
			return "", authentication.ErrAccountDenied
		}})
		return store, handler
	}
	call := func(t *testing.T, handler http.HandlerFunc, command, subject, room, signatureKey string, want int) string {
		t.Helper()
		response = ""
		source := fmt.Sprintf(`{"type":"user","userId":%q}`, subject)
		if room != "" {
			source = fmt.Sprintf(`{"type":"group","userId":%q,"groupId":%q}`, subject, room)
		}
		body := fmt.Sprintf(`{"events":[{"type":"message","mode":"active","source":%s,"webhookEventId":"event","replyToken":"reply","message":{"type":"text","text":%q}}]}`, source, command)
		mac := hmac.New(sha256.New, []byte(signatureKey))
		mac.Write([]byte(body))
		r := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(body))
		r.Header.Set("X-Line-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != want {
			t.Fatalf("%s returned %d, want %d: %s", command, w.Code, want, w.Body)
		}
		return response
	}
	list := func(t *testing.T, collection *firestore.CollectionRef) []*firestore.DocumentSnapshot {
		t.Helper()
		rows, err := collection.Documents(ctx).GetAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	root := func(s *Attendance) *firestore.DocumentRef { return db.Collection("channels").Doc(s.ChannelID) }
	seedShift := func(t *testing.T, store *Attendance, user, room string) {
		t.Helper()
		start := time.Now().UTC().Add(-time.Hour)
		if _, err := store.Punch(ctx, room, user, "private-punch-evidence", "clock-in", start, start.UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, command, query string
		count                int
	}{{"punch_menu", "打卡", "launch", 5}, {"leave_menu", "請假", "leave", 1}} {
		t.Run(tc.name, func(t *testing.T) {
			store, handler := setup()
			collection := store.launches()
			if tc.query == "leave" {
				collection = store.leaveLaunches()
			}
			call(t, handler, tc.command, actorSubject, group, "wrong-test-secret", http.StatusUnauthorized)
			call(t, handler, tc.command, actorSubject, "", secret, http.StatusOK)
			active = false
			if out := call(t, handler, tc.command, actorSubject, group, secret, http.StatusOK); out != "" {
				t.Fatalf("denied identity received a launch: %s", out)
			}
			if len(list(t, collection)) != 0 {
				t.Fatal("denied event produced launch records")
			}
			active = true
			out := call(t, handler, tc.command, actorSubject, group, secret, http.StatusOK)
			pattern := regexp.MustCompile(tc.query + `=([a-f0-9]{64})`)
			links := pattern.FindAllStringSubmatch(out, -1)
			if len(links) != tc.count || len(list(t, collection)) != tc.count || len(list(t, store.requests())) != 0 || len(list(t, store.user(actor).Collection("attendance"))) != 0 {
				t.Fatalf("launch menu must issue only expiring action links: %s", out)
			}
			var actions []string
			for _, match := range links {
				row, err := collection.Doc(firestorekey.Encode(match[1])).Get(ctx)
				if err != nil {
					t.Fatal(err)
				}
				var issued launch
				if err := row.DataTo(&issued); err != nil || issued.GroupID != group || !issued.ExpiresAt.After(time.Now()) {
					t.Fatalf("unscoped or expired launch: %+v (%v)", issued, err)
				}
				actions = append(actions, issued.Action)
			}
			if tc.query == "launch" && !slices.Equal(actions, []string{"clock-in", "clock-out", "break-start", "break-end", "confirm-rest"}) {
				t.Fatalf("unexpected punch menu actions: %v", actions)
			}
		})
	}

	t.Run("group_board", func(t *testing.T) {
		store, handler := setup()
		seedShift(t, store, actor, group)
		seedShift(t, store, peer, foreignGroup)
		before := correctionSnapshot(t, ctx, root(store), actor, peer)
		out := call(t, handler, "出勤", actorSubject, group, secret, http.StatusOK)
		if !strings.Contains(out, "上班中　1 人") || strings.Contains(out, actor) || strings.Contains(out, peer) || strings.Contains(out, "private-punch-evidence") {
			t.Fatalf("board returned another group's count or exposed private evidence: %s", out)
		}
		if out := call(t, handler, "出勤", actorSubject, foreignGroup, secret, http.StatusOK); out != "" {
			t.Fatalf("cross-group board exposed: %s", out)
		}
		member = false
		if out := call(t, handler, "出勤", actorSubject, group, secret, http.StatusOK); out != "" {
			t.Fatalf("revoked member saw the board: %s", out)
		}
		if !maps.Equal(before, correctionSnapshot(t, ctx, root(store), actor, peer)) {
			t.Fatal("board query changed attendance state")
		}
	})

	t.Run("missing_clock_out", func(t *testing.T) {
		store, handler := setup()
		seedShift(t, store, actor, group)
		seedShift(t, store, peer, foreignGroup)
		before := correctionSnapshot(t, ctx, root(store), actor, peer)
		if out := call(t, handler, "漏下班", peerSubject, group, secret, http.StatusOK); !strings.Contains(out, "沒有未結束班次") || strings.Contains(out, "launch=") {
			t.Fatalf("peer learned another account's shift: %s", out)
		}
		if out := call(t, handler, "漏下班", actorSubject, foreignGroup, secret, http.StatusOK); out != "" {
			t.Fatalf("query crossed group membership: %s", out)
		}
		member = false
		if out := call(t, handler, "漏下班", actorSubject, group, secret, http.StatusOK); out != "" || len(list(t, store.launches())) != 0 {
			t.Fatalf("revoked member received a card: %s", out)
		}
		member = true
		out := call(t, handler, "漏下班", actorSubject, group, secret, http.StatusOK)
		if !strings.Contains(out, "仍有未結束班次") || strings.Contains(out, actor) || strings.Contains(out, "private-punch-evidence") {
			t.Fatalf("incorrect public hint: %s", out)
		}
		rows := list(t, store.launches())
		if len(rows) != 1 || rows[0].Data()["groupID"] != group || rows[0].Data()["action"] != "clock-out" {
			t.Fatal("missing clock-out may issue only a scoped clock-out link")
		}
		if !maps.Equal(before, correctionSnapshot(t, ctx, root(store), actor, peer)) {
			t.Fatal("query changed attendance before a located punch")
		}
	})
}
