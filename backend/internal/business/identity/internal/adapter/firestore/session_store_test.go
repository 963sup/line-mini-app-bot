package firestore_test

import (
	"context"
	"encoding/json"
	"errors"
	identityhttp "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/adapter/http"
	identityline "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/adapter/line"
	identitydomain "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/domain"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	lineplatform "github.com/963sup/line-mini-app-bot/internal/platform/line"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	sessiondb "github.com/963sup/line-mini-app-bot/internal/business/identity/internal/adapter/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/internal/application/session"
)

func TestRevocationAndExpiry(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "identity-session-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	store := &sessiondb.SessionStore{Client: client, Issuer: lineplatform.Issuer, Provider: "fixture"}
	accountID := seedSessionAccount(t, client, store.Provider, "actor")
	svc := session.New(store, "channel")
	now := time.Now().UTC().Truncate(time.Second)
	svc.Now = func() time.Time { return now }
	_, token, csrf, err := svc.Create(ctx, session.User{Subject: "actor", ExpiresAt: now.Add(time.Hour)}, "", accountID)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.New(store, "other").Revoke(ctx, token, csrf); !errors.Is(err, session.ErrCSRF) {
		t.Fatalf("wrong channel: %v", err)
	}
	if err := svc.Revoke(ctx, token, token); !errors.Is(err, session.ErrCSRF) {
		t.Fatalf("wrong CSRF: %v", err)
	}
	now = now.Add(22 * time.Minute)
	renewed, err := svc.Refresh(ctx, token, csrf, accountID)
	if err != nil || renewed.Revision != 2 {
		t.Fatalf("refresh revision %d: %v", renewed.Revision, err)
	}
	now = now.Add(time.Hour)
	if _, err := svc.Load(ctx, token); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("expired session: %v", err)
	}
	mux := http.NewServeMux()
	httpapi.RegisterIdentity(mux, &identityhttp.Authenticator{Sessions: svc})
	for _, tc := range []struct {
		origin, proof string
		status        int
	}{
		{"https://other.test", csrf, 403}, {"https://app.test", token, 403}, {"https://app.test", csrf, 204},
	} {
		req := httptest.NewRequest("DELETE", "https://app.test/api/v1/session", nil)
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("X-CSRF-Token", tc.proof)
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: token})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("logout got %d want %d: %s", w.Code, tc.status, w.Body.String())
		}
		if tc.status == 403 {
			if got, err := store.Get(ctx, session.Key(token), svc.ChannelID, renewed.ExpiresAt.Add(-time.Second)); err != nil || got.Revision != renewed.Revision {
				t.Fatalf("denied logout changed session: %+v %v", got, err)
			}
		}
	}
	if _, err := store.Get(ctx, session.Key(token), svc.ChannelID, renewed.ExpiresAt.Add(-time.Second)); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("revoked document: %v", err)
	}
	if err := svc.Revoke(ctx, token, csrf); err != nil {
		t.Fatalf("repeat revocation: %v", err)
	}
}

func seedSessionAccount(t *testing.T, db *firestore.Client, provider, subject string) string {
	t.Helper()
	id := uuid.NewString()
	if _, err := db.Collection("users").Doc(id).Create(t.Context(), map[string]any{"state": "active"}); err != nil {
		t.Fatal(err)
	}
	ref := db.Collection("externalIdentities").Doc(firestorekey.Encode(lineplatform.Issuer, provider, subject))
	if _, err := ref.Set(t.Context(), map[string]any{"userId": id, "issuer": lineplatform.Issuer, "provider": provider, "subject": subject}); err != nil {
		t.Fatal(err)
	}
	return id
}

type sessionVerifier struct{ now time.Time }

func (v sessionVerifier) Verify(_ context.Context, token string) (authentication.VerifiedIdentity, error) {
	if token != "current" {
		return authentication.VerifiedIdentity{}, authentication.ErrRejectedToken
	}
	return authentication.VerifiedIdentity{Subject: "U" + strings.Repeat("a", 32), Name: "member", ExpiresAt: v.now.Add(time.Hour)}, nil
}
func TestBrowserSessionAuthorityLifecycle(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "identity-lifecycle-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store := &sessiondb.SessionStore{Client: db, Issuer: lineplatform.Issuer, Provider: db.Collection("tests").NewDoc().ID}
	now := time.Now().UTC().Truncate(time.Second)
	svc := session.New(store, "current-channel")
	svc.Now = func() time.Time { return now }
	accounts := identityline.Accounts{Store: sessiondb.Accounts{Client: db}, Provider: store.Provider}
	mux := http.NewServeMux()
	(&identityhttp.Authenticator{ChannelID: svc.ChannelID, Sessions: svc, Verifier: sessionVerifier{now}, ResolveAccount: accounts.Resolve}).Register(mux)
	call := func(method, path, bearer, cookie string, proofs, origins []string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://app.test/api/v1/"+path, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "__Host-session", Value: cookie})
		}
		for _, v := range proofs {
			r.Header.Add("X-CSRF-Token", v)
		}
		for _, v := range origins {
			r.Header.Add("Origin", v)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, want, w.Body)
		}
		if want >= 400 && len(w.Result().Cookies()) != 0 {
			t.Fatal("denial issued a cookie")
		}
		return w
	}
	origin := []string{"https://app.test"}
	accountID := seedSessionAccount(t, db, store.Provider, "foreign")
	other := session.New(store, "other-channel")
	_, foreign, _, err := other.Create(ctx, session.User{Subject: "foreign", ExpiresAt: now.Add(time.Hour)}, "", accountID)
	if err != nil {
		t.Fatal(err)
	}
	call("POST", "session", "expired", foreign, nil, origin, 401)
	call("POST", "session", "current", foreign, nil, []string{origin[0], "https://other.test"}, 400)
	login := call("POST", "session", "current", foreign, nil, origin, 200)
	if _, err := other.Load(ctx, foreign); err != nil {
		t.Fatalf("foreign session changed: %v", err)
	}
	first := login.Result().Cookies()[0]
	login = call("POST", "session", "current", first.Value, nil, origin, 200)
	cookie := login.Result().Cookies()[0]
	if !cookie.Secure || !cookie.HttpOnly || cookie.Path != "/" || cookie.Value == first.Value {
		t.Fatal("session rotation failed")
	}
	call("GET", "me", "", first.Value, nil, nil, 401)
	var payload struct {
		CsrfToken string
		User      struct{ UserId string }
	}
	if err := json.Unmarshal(login.Body.Bytes(), &payload); err != nil || !identitydomain.ValidUserID(payload.User.UserId) || !session.ValidToken(payload.CsrfToken) {
		t.Fatal("invalid account or token")
	}
	csrf := []string{payload.CsrfToken}
	me := call("GET", "me", "", cookie.Value, csrf, nil, 200)
	if !strings.Contains(me.Body.String(), payload.User.UserId) {
		t.Fatal("wrong account")
	}
	subject := "U" + strings.Repeat("a", 32)
	ref := db.Collection("sessions").Doc(session.Key(cookie.Value))
	snapshot, err := ref.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	document := snapshot.Data()
	if document["schemaVersion"] != int64(2) || document["subject"] != subject || document["accountId"] != payload.User.UserId || document["userID"] != nil {
		t.Fatalf("session identity fields are inconsistent: %v", document)
	}
	legacy := db.Collection("sessions").Doc(session.Key(first.Value))
	document["schemaVersion"] = 2
	document["userID"] = subject
	delete(document, "subject")
	delete(document, "accountId")
	if _, err := legacy.Create(ctx, document); err != nil {
		t.Fatal(err)
	}
	call("GET", "me", "", first.Value, csrf, nil, 401)
	call("POST", "session/refresh", "", first.Value, csrf, origin, 401)
	document["schemaVersion"] = 1
	delete(document, "absoluteExpiresAt")
	delete(document, "lastRenewedAt")
	delete(document, "revision")
	if _, err := legacy.Set(ctx, document); err != nil {
		t.Fatal(err)
	}
	call("GET", "me", "", first.Value, csrf, nil, 401)
	call("POST", "session/refresh", "", first.Value, csrf, origin, 401)
	call("DELETE", "session", "", first.Value, csrf, origin, 204)
	if _, err := legacy.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatalf("legacy logout did not remove the document: %v", err)
	}
	now = now.Add(22 * time.Minute)
	setActive := func(state string) {
		t.Helper()
		if _, err := db.Collection("users").Doc(payload.User.UserId).Update(ctx, []firestore.Update{{Path: "state", Value: state}}); err != nil {
			t.Fatal(err)
		}
	}
	setActive("inactive")
	if _, err := svc.Refresh(ctx, cookie.Value, csrf[0], payload.User.UserId); !errors.Is(err, identitydomain.ErrInactiveAccount) {
		t.Fatalf("transactional refresh: %v", err)
	}
	if _, _, _, err := svc.Create(ctx, session.User{Subject: subject, ExpiresAt: now.Add(time.Hour)}, cookie.Value, payload.User.UserId); !errors.Is(err, identitydomain.ErrInactiveAccount) {
		t.Fatalf("transactional rotation: %v", err)
	}
	call("GET", "me", "", cookie.Value, csrf, nil, 403)
	call("POST", "session/refresh", "", cookie.Value, csrf, origin, 403)
	setActive("active")
	call("POST", "session/refresh", "", cookie.Value, []string{cookie.Value}, origin, 403)
	before, err := svc.Load(ctx, cookie.Value)
	if err != nil || before.Revision != 1 {
		t.Fatal("denied refresh changed session")
	}
	call("POST", "session/refresh", "", cookie.Value, csrf, origin, 200)
	call("DELETE", "session", "", cookie.Value, []string{csrf[0], cookie.Value}, origin, 400)
	after, err := svc.Load(ctx, cookie.Value)
	if err != nil || after.Revision != 2 {
		t.Fatal("invalid renewal or premature logout")
	}
	bindingRef := db.Collection("externalIdentities").Doc(firestorekey.Encode(lineplatform.Issuer, accounts.Provider, subject))
	binding, err := bindingRef.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bindingRef.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	call("GET", "me", "", cookie.Value, csrf, nil, 401)
	if recreated, err := bindingRef.Get(ctx); err == nil || recreated.Exists() {
		t.Fatal("cookie recreated a deleted identity binding")
	}
	changed := binding.Data()
	changed["userId"] = accountID
	if _, err := bindingRef.Create(ctx, changed); err != nil {
		t.Fatal(err)
	}
	call("GET", "me", "", cookie.Value, csrf, nil, 401)
	call("POST", "session/refresh", "", cookie.Value, csrf, origin, 401)
	if _, err := svc.Refresh(ctx, cookie.Value, csrf[0], accountID); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("transaction accepted a different account: %v", err)
	}
	if _, err := bindingRef.Set(ctx, binding.Data()); err != nil {
		t.Fatal(err)
	}
	call("GET", "me", "", cookie.Value, csrf, nil, 401)
	call("GET", "me", "", first.Value, csrf, nil, 401)
	call("POST", "session/refresh", "", cookie.Value, csrf, origin, 401)
	if _, err := svc.Refresh(ctx, cookie.Value, csrf[0], payload.User.UserId); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("transaction restored an older session after rebinding: %v", err)
	}
	fresh := call("POST", "session", "current", "", nil, origin, 200).Result().Cookies()[0]
	call("GET", "me", "", fresh.Value, nil, nil, 200)
	call("DELETE", "session", "", cookie.Value, csrf, origin, 204)
	call("POST", "session/refresh", "", cookie.Value, csrf, origin, 401)
	call("GET", "me", "", cookie.Value, csrf, nil, 401)
}

func TestConcurrentSessionRenewAndRevocation(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "identity-session-order")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store := &sessiondb.SessionStore{Client: db, Issuer: lineplatform.Issuer, Provider: db.Collection("tests").NewDoc().ID}
	svc := session.New(store, "channel")
	now := time.Now().UTC().Truncate(time.Second)
	svc.Now = func() time.Time { return now }
	account := seedSessionAccount(t, db, store.Provider, "actor")
	_, token, csrf, err := svc.Create(ctx, session.User{Subject: "actor", ExpiresAt: now.Add(time.Hour)}, "", account)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(22 * time.Minute)
	start := make(chan struct{})
	refresh, revoke := make(chan error, 1), make(chan error, 1)
	go func() {
		<-start
		_, err := svc.Refresh(ctx, token, csrf, account)
		refresh <- err
	}()
	go func() {
		<-start
		revoke <- svc.Revoke(ctx, token, csrf)
	}()
	close(start)
	if err := <-refresh; err != nil && !errors.Is(err, session.ErrInvalid) {
		t.Errorf("concurrent renewal: %v", err)
	}
	if err := <-revoke; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(ctx, token, csrf, account); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("renewal after committed revocation: %v", err)
	}
	if _, err := svc.Load(ctx, token); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("load after committed revocation: %v", err)
	}

	// Simulate a document written by a revision with a newer schema.
	_, newer, proof, err := svc.Create(ctx, session.User{Subject: "actor", ExpiresAt: now.Add(time.Hour)}, "", account)
	if err != nil {
		t.Fatal(err)
	}
	ref := db.Collection("sessions").Doc(session.Key(newer))
	if _, err := ref.Update(ctx, []firestore.Update{{Path: "schemaVersion", Value: 100}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Load(ctx, newer); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("newer schema authenticated: %v", err)
	}
	mux := http.NewServeMux()
	httpapi.RegisterIdentity(mux, &identityhttp.Authenticator{Sessions: svc})
	logout := func(proof string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodDelete, "https://app.test/api/v1/session", nil)
		req.Header.Set("Origin", "https://app.test")
		req.Header.Set("X-CSRF-Token", proof)
		req.AddCookie(&http.Cookie{Name: "__Host-session", Value: newer})
		result := httptest.NewRecorder()
		mux.ServeHTTP(result, req)
		if result.Code != want {
			t.Fatalf("logout for unknown schema: got %d, want %d (%s)", result.Code, want, result.Body)
		}
	}
	logout(csrf, http.StatusForbidden)
	if doc, err := ref.Get(ctx); err != nil || !doc.Exists() {
		t.Fatalf("invalid proof removed newer document: %v", err)
	}
	logout(proof, http.StatusNoContent)
	if _, err := ref.Get(ctx); status.Code(err) != codes.NotFound {
		t.Fatalf("valid logout left newer document behind: %v", err)
	}
}
