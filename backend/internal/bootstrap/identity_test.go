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

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	navigation "github.com/963sup/line-mini-app-bot/internal/transport/line/navigation"
	"github.com/google/uuid"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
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
	auth := composition.NewAuthenticator("11", "", &lineplatform.Verifier{ChannelID: "11", Client: &http.Client{Transport: miniAppRoundTrip(func(*http.Request) (*http.Response, error) {
		body := fmt.Sprintf(`{"iss":"https://access.line.me","aud":"11","sub":%q,"exp":%d}`, subject, time.Now().Add(time.Hour).Unix())
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}})
	sessions, err := newSessions(true, func() (*firestore.Client, error) { return client, nil }, "11", "123")
	if err != nil {
		t.Fatal(err)
	}
	auth.BindAccounts(check.Resolve, sessions)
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
	channel := uuid.NewString()
	store := newMembershipStore(client, channel)
	root := client.Collection("channels").Doc(channel)
	orgStore := orgcomposition.New(client, channel, orgcomposition.Dependencies{OpenOrganization: membershipdb.OpenOrganization})
	owner := uuid.NewString()
	if _, err := client.Collection("users").Doc(owner).Set(ctx, map[string]string{"state": "active"}); err != nil {
		t.Fatal(err)
	}
	resource, err := orgStore.Create(ctx, owner, "Org")
	if err != nil {
		t.Fatal(err)
	}
	org := root.Collection("organizations").Doc(resource)
	service := store.InvitationsWithCode(func(string, string) string { return base64.RawURLEncoding.EncodeToString(make([]byte, 32)) })
	handle := publishInvitee(t, client, accountID)
	code, err := service.Invite(ctx, owner, "invite", org.ID, handle)
	if err != nil {
		t.Fatal(err)
	}
	rel := root.Collection("memberships").Doc(firestorekey.Encode("organization", org.ID, accountID))
	if _, err := rel.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatalf("membership before acceptance: %v", err)
	}
	handler := linetransport.WebhookHandler("test-secret", func(context.Context, string, messaging_api.MessageInterface) error { return nil }, linetransport.Dispatch{ResolveAccount: check.Resolve, EarlyCommands: []linetransport.Handler{membershipdb.LINEHandler(service)}})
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

type miniAppRoundTrip func(*http.Request) (*http.Response, error)

func (f miniAppRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMiniAppProfiles(t *testing.T) {
	// Legacy keys cannot mix a different audience into the selected profile.
	t.Setenv("LINE_MINI_APP_CHANNEL_ID", "999")
	t.Setenv("LINE_MINI_APP_LIFF_ID", "999-legacy")
	t.Setenv("LINE_MINI_APP_WEB_URL", "https://attacker.example/miniapp")
	for _, test := range []struct{ environment, channelID, liffID string }{
		{"", "2012412007", "2012412007-0xCIzCmZ"},
		{"developing", "2012412007", "2012412007-0xCIzCmZ"},
		{"review", "2012412008", "2012412008-L7dYhvM1"},
		{"published", "2012412009", "2012412009-Xp2CQWOP"},
	} {
		t.Run(test.environment, func(t *testing.T) {
			prefix := "LINE_MINI_APP_" + strings.ToUpper(test.environment) + "_"
			if test.environment == "" {
				prefix = "LINE_MINI_APP_DEVELOPING_"
			}
			t.Setenv(prefix+"CHANNEL_ID", test.channelID)
			t.Setenv(prefix+"LIFF_ID", test.liffID)
			endpoint := "https://app.example/miniapp?view=desktop"
			t.Setenv(prefix+"ENDPOINT_URL", endpoint)
			client := &http.Client{}
			auth, endpointURL, err := miniAppAuthenticator(test.environment, client)
			if err != nil {
				t.Fatal(err)
			}
			auth.BindAccounts(func(_ context.Context, subject string) (string, error) { return subject, nil }, nil)
			if auth.ChannelID() != test.channelID || auth.LIFFID() != test.liffID {
				t.Fatalf("mixed profile: channel=%s LIFF=%s", auth.ChannelID(), auth.LIFFID())
			}
			mux := http.NewServeMux()
			auth.Register(mux)
			link := miniAppURL(auth.LIFFID())
			if link != "https://miniapp.line.me/"+test.liffID {
				t.Fatalf("unexpected permanent link %q", link)
			}
			event := webhook.PostbackEvent{Mode: "active", ReplyToken: "reply", Source: webhook.UserSource{UserId: "user"}, Postback: &webhook.PostbackContent{Data: "action=miniapp"}}
			reply, handled, err := (navigation.Menu{}).Handler(link, endpointURL, nil).Handle(t.Context(), event)
			if err != nil || !handled {
				t.Fatalf("mini app navigation: %v", err)
			}
			card := reply.Message.(*messaging_api.TemplateMessage)
			action := card.Template.(*messaging_api.ButtonsTemplate).Actions[0].(*messaging_api.UriAction)
			if action.Uri != link || action.AltUri == nil || action.AltUri.Desktop != endpoint {
				t.Fatal("each profile must keep its permalink and use the selected desktop endpoint")
			}
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/miniapp/config", nil))
			var config struct {
				LIFFID string `json:"liffId"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &config); err != nil || response.Code != http.StatusOK || config.LIFFID != test.liffID {
				t.Fatalf("unexpected config: %s (%v)", response.Body, err)
			}
			otherChannel := "2012412009"
			if test.channelID == otherChannel {
				otherChannel = "2012412007"
			}
			for _, audience := range []string{test.channelID, otherChannel} {
				client.Transport = miniAppRoundTrip(func(r *http.Request) (*http.Response, error) {
					if err := r.ParseForm(); err != nil || r.Form.Get("client_id") != test.channelID {
						t.Fatalf("verification must use only selected channel: %v", err)
					}
					body := fmt.Sprintf(`{"iss":"https://access.line.me","sub":"user","aud":%q,"exp":%d}`, audience, time.Now().Add(time.Hour).Unix())
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
				})
				req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
				req.Header.Set("Authorization", "Bearer test-token")
				response := httptest.NewRecorder()
				mux.ServeHTTP(response, req)
				want := http.StatusUnauthorized
				if audience == test.channelID {
					want = http.StatusOK
				}
				if response.Code != want {
					t.Fatalf("audience %s: got %d, want %d: %s", audience, response.Code, want, response.Body)
				}
			}
		})
	}
}

func TestMiniAppProfileRejectsUnknownEnvironment(t *testing.T) {
	for _, environment := range []string{"production", "Review", " developing", "published,developing"} {
		if auth, _, err := newMiniAppAuthenticator(environment); err == nil || auth != nil {
			t.Fatalf("accepted invalid environment %q", environment)
		}
	}
}

func TestMiniAppSelectedConfigurationValidation(t *testing.T) {
	const prefix = "LINE_MINI_APP_REVIEW_"
	defaults := map[string]string{"CHANNEL_ID": "123", "LIFF_ID": "123-example", "ENDPOINT_URL": "https://app.example/miniapp/nested?view=desktop&source=line"}
	for _, stage := range []string{"DEVELOPING", "PUBLISHED"} {
		for key := range defaults {
			t.Setenv("LINE_MINI_APP_"+stage+"_"+key, "")
		}
	}
	for key, value := range defaults {
		t.Setenv(prefix+key, value)
	}
	if _, endpoint, err := newMiniAppAuthenticator("review"); err != nil || endpoint != defaults["ENDPOINT_URL"] {
		t.Fatalf("unselected profiles must not be required: %v", err)
	}
	for _, test := range []struct{ key, value string }{
		{"CHANNEL_ID", ""},
		{"CHANNEL_ID", "123x"},
		{"CHANNEL_ID", " 123"},
		{"LIFF_ID", ""},
		{"LIFF_ID", "999-other"},
		{"LIFF_ID", "123-"},
		{"ENDPOINT_URL", ""},
		{"ENDPOINT_URL", "http://app.example/miniapp"},
		{"ENDPOINT_URL", "/miniapp"},
		{"ENDPOINT_URL", "https://user:password@app.example/miniapp"},
		{"ENDPOINT_URL", "https://app.example/miniapp#fragment"},
	} {
		t.Run(test.key+"/"+test.value, func(t *testing.T) {
			t.Setenv(prefix+test.key, test.value)
			auth, endpoint, err := newMiniAppAuthenticator("review")
			if err == nil || auth != nil || endpoint != "" || !strings.Contains(err.Error(), prefix+test.key) {
				t.Fatalf("invalid selected setting not rejected by key: %v", err)
			}
		})
	}
	// Existing legacy keys cannot supply a missing selected value.
	t.Setenv(prefix+"LIFF_ID", "")
	t.Setenv("LINE_MINI_APP_LIFF_ID", "123-legacy")
	if _, _, err := newMiniAppAuthenticator("review"); err == nil {
		t.Fatal("legacy fallback must not enable a profile")
	}
	// Configuration does not mutate process settings or derive a URL from a request.
	if os.Getenv(prefix+"ENDPOINT_URL") != defaults["ENDPOINT_URL"] {
		t.Fatal("configuration changed runtime settings")
	}
}

func TestGroupMembershipResolvesOnlyActiveProviderBinding(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-reverse-identity")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	connect := func() (*firestore.Client, error) { return client, nil }
	accounts, err := newLineAccounts("123", "123", true, connect)
	if err != nil {
		t.Fatal(err)
	}
	subject := "U" + strings.ReplaceAll(uuid.NewString(), "-", "")
	group := "C" + strings.Repeat("1", 32)
	actor, err := accounts.Resolve(ctx, subject)
	if err != nil {
		t.Fatal(err)
	}
	binding := client.Collection("externalIdentities").Doc(firestorekey.Encode(lineplatform.Issuer, "123", subject))
	account := client.Collection("users").Doc(actor)
	updated := func(ref *firestore.DocumentRef) time.Time {
		t.Helper()
		snap, err := ref.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return snap.UpdateTime
	}
	for _, tc := range []struct {
		name, provider, profile string
		externalStatus          int
		disabled, allowed       bool
		wantErr                 bool
	}{
		{"active binding", "123", subject, http.StatusOK, false, true, false},
		{"lost group membership", "123", "", http.StatusNotFound, false, false, false},
		{"different provider profile", "123", "U" + strings.Repeat("b", 32), http.StatusOK, false, false, true},
		{"provider unavailable", "123", "", http.StatusServiceUnavailable, false, false, true},
		{"other provider", "456", "", 0, false, false, true},
		{"account deactivated", "123", "", 0, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lookupAccounts, err := newLineAccounts(tc.provider, tc.provider, true, connect)
			if err != nil {
				t.Fatal(err)
			}
			if tc.disabled {
				if _, err := account.Update(ctx, []firestore.Update{{Path: "state", Value: "disabled"}}); err != nil {
					t.Fatal(err)
				}
			}
			beforeAccount, beforeBinding := updated(account), updated(binding)
			calls := 0
			lookup := lineMembership(lookupAccounts, "fixture", time.Second, miniAppRoundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodGet || r.URL.Path != "/v2/bot/group/"+group+"/member/"+subject {
					t.Fatalf("unexpected membership request: %s %s", r.Method, r.URL.Path)
				}
				if tc.externalStatus == 0 {
					t.Fatal("unqualified local account reached the provider")
				}
				return &http.Response{StatusCode: tc.externalStatus, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"userId":%q}`, tc.profile)))}, nil
			}))
			member, err := lookup.IsMember(ctx, group, actor)
			wantCalls := 0
			if tc.externalStatus != 0 {
				wantCalls = 1
			}
			if member != tc.allowed || (err != nil) != tc.wantErr || calls != wantCalls {
				t.Fatalf("membership=%v calls=%d error=%v", member, calls, err)
			}
			if !beforeAccount.Equal(updated(account)) || !beforeBinding.Equal(updated(binding)) {
				t.Fatal("lookup changed account or binding")
			}
		})
	}
}

func publishInvitee(t *testing.T, db *firestore.Client, user string) string {
	t.Helper()
	handle := "p-" + uuid.NewString()
	if _, err := db.Collection("users").Doc(user).Update(t.Context(), []firestore.Update{{Path: "profile", Value: map[string]any{"handle": handle, "displayName": "Invitee", "visible": true, "revision": 1}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("profileHandles").Doc(handle).Create(t.Context(), map[string]string{"userId": user}); err != nil {
		t.Fatal(err)
	}
	return handle
}
