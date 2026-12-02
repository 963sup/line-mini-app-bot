package bootstrap

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	summarydb "github.com/963sup/line-mini-app-bot/internal/business/summary/adapter/firestore"
	summaryline "github.com/963sup/line-mini-app-bot/internal/business/summary/adapter/line"
	"github.com/963sup/line-mini-app-bot/internal/business/summary/domain/entity/messagecollection"
	summaryentity "github.com/963sup/line-mini-app-bot/internal/business/summary/domain/entity/summarization"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/google/uuid"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

type capturedQueue []summaryentity.Job

func (q *capturedQueue) Enqueue(_ context.Context, job summaryentity.Job) error {
	*q = append(*q, job)
	return nil
}

func TestSignedSummarySourceLifecycle(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "summary-webhook-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store := &summarydb.Summary{Client: db, ChannelID: uuid.NewString()}
	var queue capturedQueue
	app := &summaryline.Summary{Store: store, Queue: &queue}
	actor := uuid.NewString()
	replies := 0
	h := linetransport.WebhookHandler("channel", func(_ context.Context, token string, _ messaging_api.MessageInterface) error {
		if token != "reply" {
			t.Fatalf("wrong reply token %s", token)
		}
		replies++
		return nil
	}, linetransport.Dispatch{ResolveAccount: func(_ context.Context, subject string) (string, error) {
		if subject != "U"+strings.Repeat("b", 32) {
			return "", fmt.Errorf("unexpected actor")
		}
		return actor, nil
	}, Commands: []linetransport.Handler{app.Handler(), {Handle: app.Collect}}})
	group, other := "C"+strings.Repeat("a", 32), "C"+strings.Repeat("c", 32)
	root := db.Collection("channels").Doc(store.ChannelID).Collection("summaryGroups")
	stamp := time.Now().Add(-time.Second).UnixMilli()
	post := func(secret, room, kind, body string, offset int64, want int) {
		t.Helper()
		raw := fmt.Sprintf(`{"events":[{"type":%q,"timestamp":%d,"mode":"active","replyToken":"reply","webhookEventId":"event-%d","source":{"type":"group","groupId":%q,"userId":"Ubbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},%s}]}`, kind, stamp+offset, offset, room, body)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(raw))
		r := httptest.NewRequest("POST", "/", strings.NewReader(raw))
		r.Header.Set("X-Line-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		h(w, r)
		if w.Code != want {
			t.Fatalf("%s status %d: %s", kind, w.Code, w.Body.String())
		}
	}
	message := func(text string) string {
		return fmt.Sprintf(`"message":{"type":"text","id":"source","text":%q}`, text)
	}
	read := func(room string) messagecollection.Message {
		t.Helper()
		snap, err := root.Doc(firestorekey.Encode(room)).Collection("summaryMessages").Doc(firestorekey.Encode("source")).Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var m messagecollection.Message
		if err := snap.DataTo(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	for _, room := range []string{group, other} {
		post("channel", room, "message", message("original"), 0, 200)
	}
	if got := read(group); got.UserID != actor || got.Text != "original" {
		t.Fatal("unresolved source identity")
	}
	post("wrong", group, "messageEdited", message("invalid"), 1, 401)
	post("wrong", group, "unsend", `"unsend":{"messageId":"source"}`, 2, 401)
	if got := read(group); got.Text != "original" || got.Deleted {
		t.Fatal("invalid signature changed source")
	}
	post("channel", group, "messageEdited", message("edited"), 3, 200)
	if got := read(group); got.Text != "edited" || got.EditedAt != stamp+3 {
		t.Fatalf("edit failed: %+v", got)
	}
	post("channel", group, "messageEdited", message("older"), 2, 200)
	if read(group).Text != "edited" {
		t.Fatal("older edit replaced current source")
	}
	post("channel", group, "unsend", `"unsend":{"messageId":"source"}`, 4, 200)
	post("channel", group, "message", message("original"), 0, 200)
	if got := read(group); !got.Deleted || got.Text != "" || read(other).Text != "original" {
		t.Fatal("withdrawal scope or replay failed")
	}
	post("wrong", group, "message", message("摘要"), 5, 401)
	if replies != 0 || len(queue) != 0 {
		t.Fatal("unexpected dispatch before authorized command")
	}
	post("channel", group, "message", message("摘要"), 5, 200)
	post("channel", group, "message", message("摘要"), 5, 200)
	if len(queue) != 2 || queue[0].GroupID != group || queue[0].ID != queue[1].ID || queue[0].RetryKey != queue[1].RetryKey || replies != 2 {
		t.Fatal("redelivery changed job identity")
	}
	jobs, err := root.Doc(firestorekey.Encode(group)).Collection("summaryJobs").Documents(ctx).GetAll()
	if err != nil || len(jobs) != 1 || jobs[0].Ref.ID != queue[0].ID {
		t.Fatal("unexpected persisted jobs", err)
	}
}
