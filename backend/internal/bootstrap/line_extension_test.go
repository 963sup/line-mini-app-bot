package bootstrap

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

func TestAdditionalCapabilityAtSignedWebhook(t *testing.T) {
	h := linetransport.Handler{Owner: "example", Commands: []string{"/example", "/ex"}, Postbacks: []string{"example-open"}}
	h.Handle = func(_ context.Context, event webhook.EventInterface) (linetransport.Reply, bool, error) {
		var token string
		switch e := event.(type) {
		case webhook.MessageEvent:
			text, ok := e.Message.(webhook.TextMessageContent)
			if !ok || !slices.Contains(h.Commands, text.Text) {
				return linetransport.Reply{}, false, nil
			}
			token = e.ReplyToken
		case webhook.PostbackEvent:
			if e.Postback == nil {
				return linetransport.Reply{}, false, nil
			}
			query, ok := linetransport.ParsePostback(e.Postback.Data)
			if !ok || !slices.Contains(h.Postbacks, query.Get("action")) {
				return linetransport.Reply{}, false, nil
			}
			token = e.ReplyToken
		default:
			return linetransport.Reply{}, false, nil
		}
		return linetransport.Reply{Token: token, Message: &messaging_api.TextMessage{Text: "example"}}, true, nil
	}
	mux := http.NewServeMux()
	var tokens []string
	linetransport.RegisterWebhook(mux, "example", "test-secret", func(_ context.Context, token string, message messaging_api.MessageInterface) error {
		if message.(*messaging_api.TextMessage).Text != "example" {
			t.Fatal(message)
		}
		tokens = append(tokens, token)
		return nil
	}, linetransport.Dispatch{ResolveAccount: func(context.Context, string) (string, error) { return "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", nil }, Commands: []linetransport.Handler{h}})
	body := `{"events":[
		{"type":"message","message":{"type":"text","text":"/example"},"replyToken":"command"},
		{"type":"message","message":{"type":"text","text":"/ex"},"replyToken":"alias"},
		{"type":"postback","postback":{"data":"action=example-open"},"replyToken":"postback"},
		{"type":"message","message":{"type":"text","text":"other"},"replyToken":"unknown"}]}`
	mac := hmac.New(sha256.New, []byte("test-secret"))
	mac.Write([]byte(body))
	request := httptest.NewRequest(http.MethodPost, "/webhooks/line/example", strings.NewReader(body))
	request.Header.Set("X-Line-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !slices.Equal(tokens, []string{"command", "alias", "postback"}) {
		t.Fatalf("status=%d reply tokens=%v", response.Code, tokens)
	}
}

func TestSignedTeamObservationWritesOnlyRoomFacts(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-observed-team-signed")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	group, foreign := "C"+strings.Repeat("a", 32), "C"+strings.Repeat("b", 32)
	const secret = "test-room-secret"
	observer := teamcomposition.NewObservations(db, root.ID).LINEObserver(func(context.Context, string) string { return "Room name" })
	handler := linetransport.WebhookHandler(secret, nil, linetransport.Dispatch{Observers: []linetransport.Observer{observer}})
	call := func(kind, id, key string, at time.Time, want int) {
		t.Helper()
		body := fmt.Sprintf(`{"events":[{"type":%q,"mode":"active","source":{"type":"group","groupId":%q},"webhookEventId":%q,"timestamp":%d}]}`, kind, group, id, at.UnixMilli())
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(body))
		r := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(body))
		r.Header.Set("X-Line-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		handler(w, r)
		if w.Code != want {
			t.Fatalf("event %s returned %d, want %d: %s", id, w.Code, want, w.Body)
		}
	}
	rooms := root.Collection("teamLineGroups")
	room := rooms.Doc(group)
	now := time.Now().UTC()
	call("join", "unauthenticated", "other-test-secret", now, http.StatusUnauthorized)
	if docs, err := rooms.Documents(ctx).GetAll(); err != nil || len(docs) != 0 {
		t.Fatalf("invalid signature persisted a room: %v (%v)", docs, err)
	}
	call("join", "join", secret, now, http.StatusOK)
	joined, err := room.Get(ctx)
	if err != nil || joined.Data()["lineDisconnected"] != false || joined.Data()["teamId"] != nil {
		t.Fatalf("join did not record only room state: %v (%v)", joined, err)
	}
	later := now.Add(time.Second)
	call("leave", "leave", secret, later, http.StatusOK)
	left, err := room.Get(ctx)
	if err != nil || left.Data()["lineDisconnected"] != true {
		t.Fatalf("leave not recorded: %v (%v)", left, err)
	}
	call("join", "join", secret, now, http.StatusOK)
	call("leave", "leave", secret, later, http.StatusOK)
	current, err := room.Get(ctx)
	if err != nil || !current.UpdateTime.Equal(left.UpdateTime) || current.Data()["lineEventId"] != "leave" {
		t.Fatalf("old or duplicate event rewrote observation: %v (%v)", current, err)
	}
	if rows, err := rooms.Documents(ctx).GetAll(); err != nil || len(rows) != 1 || rows[0].Ref.ID == foreign {
		t.Fatalf("signed event modified another room: %v (%v)", rows, err)
	}
	for _, collection := range []string{"teams", "memberships", "membershipAudits", "repositories"} {
		if rows, err := root.Collection(collection).Documents(ctx).GetAll(); err != nil || len(rows) != 0 {
			t.Fatalf("observation wrote %s: %v (%v)", collection, rows, err)
		}
	}
}
