package bootstrap

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/firestore"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	identityhttp "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/http"
	"github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/line"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/application"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/google/uuid"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestProviderConfiguration(t *testing.T) {
	for _, p := range [][2]string{{"123", ""}, {"123", "456"}, {"", "456"}, {"abc", "abc"}} {
		if _, err := newLineAccounts(p[0], p[1], true, nil); err == nil {
			t.Errorf("accepted providers %v", p)
		}
	}
	if check, err := newLineAccounts("", "", false, nil); check != nil || err == nil {
		t.Fatal("missing provider configuration must fail closed")
	}
}

func TestMiniAppAndInvitationShareAccount(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-paired-identity")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	check, err := newLineAccounts("123", "123", true, func() (*firestore.Client, error) { return client, nil })
	if err != nil {
		t.Fatal(err)
	}
	subject := "U" + strings.ReplaceAll(uuid.NewString(), "-", "")
	mux := http.NewServeMux()
	auth := identityhttp.Authenticator{ChannelID: "11", ResolveAccount: check.Resolve, Verifier: &lineplatform.Verifier{ChannelID: "11", Client: &http.Client{Transport: miniAppRoundTrip(func(*http.Request) (*http.Response, error) {
		body := fmt.Sprintf(`{"iss":"https://access.line.me","aud":"11","sub":%q,"exp":%d}`, subject, time.Now().Add(time.Hour).Unix())
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}}
	auth.Sessions, err = newSessions(true, func() (*firestore.Client, error) { return client, nil }, "11")
	if err != nil {
		t.Fatal(err)
	}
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
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &user) != nil || uuid.Validate(user.UserID) != nil || user.UserID == subject {
		t.Fatalf("me: %d %s", w.Code, w.Body)
	}
	binding := client.Collection("externalIdentities").Doc(firestorekey.Encode("https://access.line.me", "123", subject))
	snap, err := binding.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id, err := snap.DataAt("userId")
	if err != nil {
		t.Fatal(err)
	}
	accountID, ok := id.(string)
	if !ok || accountID != user.UserID {
		t.Fatalf("invalid platform ID %v", id)
	}
	store := newMembershipStore(client, uuid.NewString())
	root := client.Collection("channels").Doc(store.Channel)
	orgStore := orgdb.Store{DB: store.DB, Channel: store.Channel, OpenOrganization: membershipdb.OpenOrganization}
	resource, err := orgStore.Create(ctx, "owner", "Org")
	if err != nil {
		t.Fatal(err)
	}
	org := root.Collection("organizations").Doc(resource.ID)
	service := membershipapp.Service{Store: store, Code: func(string, string) string { return base64.RawURLEncoding.EncodeToString(make([]byte, 32)) }}
	code, err := service.Invite(ctx, "owner", "invite", org.ID)
	if err != nil {
		t.Fatal(err)
	}
	rel := root.Collection("memberships").Doc(firestorekey.Encode("organization", org.ID, accountID))
	if _, err := rel.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatalf("membership before acceptance: %v", err)
	}
	handler := linetransport.WebhookHandler("test-secret", func(context.Context, string, messaging_api.MessageInterface) error { return nil }, linetransport.Dispatch{ResolveAccount: check.Resolve, EarlyCommands: []linetransport.Handler{membershipline.Handler(&service)}})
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
		if _, err := account.Update(ctx, []firestore.Update{{Path: "state", Value: state}}); err != nil {
			t.Fatal(err)
		}
	}
	login := httptest.NewRequest("POST", "/api/v1/session", strings.NewReader("{}"))
	login.Header.Set("Origin", "https://"+login.Host)
	login.Header.Set("Content-Type", "application/json")
	login.Header.Set("Authorization", "Bearer test")
	sessionResponse := httptest.NewRecorder()
	mux.ServeHTTP(sessionResponse, login)
	if sessionResponse.Code != 200 || len(sessionResponse.Result().Cookies()) != 1 {
		t.Fatalf("session creation: %d", sessionResponse.Code)
	}
	var sessionTokens struct {
		CSRF string `json:"csrfToken"`
	}
	if err := json.Unmarshal(sessionResponse.Body.Bytes(), &sessionTokens); err != nil || sessionTokens.CSRF == "" {
		t.Fatal("missing session CSRF token")
	}
	cookie := sessionResponse.Result().Cookies()[0]
	sessionMe := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/v1/me", nil)
		req.AddCookie(cookie)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res
	}
	var sessionUser struct {
		UserID string `json:"userId"`
	}
	res := sessionMe()
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &sessionUser) != nil || sessionUser.UserID != accountID {
		t.Fatalf("session identity: %d %s", res.Code, res.Body)
	}
	setState("disabled")
	if res := sessionMe(); res.Code != 403 {
		t.Fatalf("disabled session: %d", res.Code)
	}
	refresh := httptest.NewRequest("POST", "/api/v1/session/refresh", strings.NewReader("{}"))
	refresh.AddCookie(cookie)
	refresh.Header.Set("Origin", "https://"+refresh.Host)
	refresh.Header.Set("Content-Type", "application/json")
	refresh.Header.Set("X-CSRF-Token", sessionTokens.CSRF)
	denied := httptest.NewRecorder()
	mux.ServeHTTP(denied, refresh)
	if denied.Code != 403 || len(denied.Result().Cookies()) != 0 {
		t.Fatalf("disabled refresh: %d", denied.Code)
	}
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
