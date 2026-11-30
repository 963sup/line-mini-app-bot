package bootstrap

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	db "cloud.google.com/go/firestore"
	members "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	memberline "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/line"
	membership "github.com/963sup/line-mini-app-bot/internal/business/membership/application"
	keys "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	provider "github.com/963sup/line-mini-app-bot/internal/platform/line"
	identityhttp "github.com/963sup/line-mini-app-bot/internal/transport/http/identity"
	bot "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/google/uuid"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestProviderConfiguration(t *testing.T) {
	for _, p := range [][2]string{{"123", ""}, {"123", "456"}, {"", "456"}, {"abc", "abc"}} {
		if _, err := accountCheck(p[0], p[1], true, nil); err == nil {
			t.Errorf("accepted providers %v", p)
		}
	}
	if check, err := accountCheck("", "", false, nil); check != nil || err != nil {
		t.Fatal("unconfigured compatibility mode")
	}
}

func TestMiniAppAndInvitationShareAccount(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := db.NewClient(ctx, "demo-paired-identity")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	check, err := accountCheck("123", "123", true, func() (*db.Client, error) { return client, nil })
	if err != nil {
		t.Fatal(err)
	}
	subject := "U" + strings.ReplaceAll(uuid.NewString(), "-", "")
	mux := http.NewServeMux()
	auth := identityhttp.Authenticator{ChannelID: "11", CheckAccount: check, Verifier: &provider.Verifier{ChannelID: "11", Client: &http.Client{Transport: miniAppRoundTrip(func(*http.Request) (*http.Response, error) {
		body := fmt.Sprintf(`{"iss":"https://access.line.me","aud":"11","sub":%q,"exp":%d}`, subject, time.Now().Add(time.Hour).Unix())
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}}
	auth.Register(mux)
	me := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/v1/me", nil)
		r.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	w := me()
	var user struct {
		UserID string `json:"userId"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &user) != nil || user.UserID != subject {
		t.Fatalf("me: %d %s", w.Code, w.Body)
	}
	binding := client.Collection("externalIdentities").Doc(keys.Encode("https://access.line.me", "123", subject))
	snap, err := binding.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id, err := snap.DataAt("userId")
	if err != nil {
		t.Fatal(err)
	}
	accountID, ok := id.(string)
	if !ok || uuid.Validate(accountID) != nil {
		t.Fatalf("invalid platform ID %v", id)
	}
	store := members.Store{DB: client, Channel: uuid.NewString()}
	root := client.Collection("channels").Doc(store.Channel)
	org := root.Collection("organizations").Doc(uuid.NewString())
	if _, err := org.Create(ctx, map[string]any{"name": "Org"}); err != nil {
		t.Fatal(err)
	}
	if err := client.RunTransaction(ctx, func(_ context.Context, tx *db.Transaction) error {
		return members.OpenOrganization(tx, root, org.ID, "owner")
	}); err != nil {
		t.Fatal(err)
	}
	service := membership.Service{Store: store, Code: func(string, string) string { return base64.RawURLEncoding.EncodeToString(make([]byte, 32)) }}
	code, err := service.Invite(ctx, "owner", "invite", org.ID)
	if err != nil {
		t.Fatal(err)
	}
	rel := root.Collection("memberships").Doc(keys.Encode("organization", org.ID, subject))
	if _, err := rel.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatalf("membership before acceptance: %v", err)
	}
	handler := bot.WebhookHandler("test-secret", func(context.Context, string, messaging_api.MessageInterface) error { return nil }, bot.Dispatch{EarlyCommands: []bot.Handler{memberline.Handler(&service, check)}})
	body := fmt.Sprintf(`{"events":[{"type":"message","mode":"active","source":{"type":"user","userId":%q},"webhookEventId":"accept","replyToken":"reply","message":{"type":"text","text":%q}}]}`, subject, "接受邀請 "+code)
	send := func() *httptest.ResponseRecorder {
		mac := hmac.New(sha256.New, []byte("test-secret"))
		mac.Write([]byte(body))
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("X-Line-Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		handler(w, r)
		return w
	}
	account := client.Collection("users").Doc(accountID)
	setState := func(state string) {
		if _, err := account.Update(ctx, []db.Update{{Path: "state", Value: state}}); err != nil {
			t.Fatal(err)
		}
	}
	setState("disabled")
	if w := me(); w.Code != 403 {
		t.Fatalf("disabled Mini App: %d", w.Code)
	}
	if w := send(); w.Code != 200 {
		t.Fatalf("disabled webhook: %d", w.Code)
	}
	if _, err := rel.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatalf("disabled acceptance: %v", err)
	}
	setState("active")
	if w := send(); w.Code != 200 {
		t.Fatalf("webhook: %d %s", w.Code, w.Body)
	}
	if _, err := rel.Get(ctx); err != nil {
		t.Fatal(err)
	}
}
