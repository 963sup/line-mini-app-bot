package firestore_test

import (
	"errors"
	identityhttp "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/http"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"cloud.google.com/go/firestore"

	sessiondb "github.com/963sup/line-mini-app-bot/internal/business/identity/adapter/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/identity/application/session"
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
	store := &sessiondb.SessionStore{Client: client}
	svc := session.New(store, "channel")
	now := time.Now().UTC().Truncate(time.Second)
	svc.Now = func() time.Time { return now }
	_, token, csrf, err := svc.Create(ctx, session.User{ID: "actor", ExpiresAt: now.Add(time.Hour)}, "")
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
	renewed, err := svc.Refresh(ctx, token, csrf)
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
			if got, err := store.Get(ctx, session.Key(token)); err != nil || got.Revision != renewed.Revision {
				t.Fatalf("denied logout changed session: %+v %v", got, err)
			}
		}
	}
	if _, err := store.Get(ctx, session.Key(token)); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("revoked document: %v", err)
	}
	if err := svc.Revoke(ctx, token, csrf); err != nil {
		t.Fatalf("repeat revocation: %v", err)
	}
}
