package bootstrap

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	"github.com/963sup/line-mini-app-bot/internal/platform/authentication"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/browser"
	"github.com/google/uuid"
)

func TestProfileAndPreferencesHTTP(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-identity-profiles")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	actor, viewer := uuid.NewString(), uuid.NewString()
	handle := "p-" + uuid.NewString()
	next := "p-" + uuid.NewString()
	seedRepositoryTestAccounts(t, db, actor, viewer)
	auth := identitycomposition.NewAuthenticator("fixture", "fixture", nil)
	auth.BindProfiles(db)
	mux := http.NewServeMux()
	auth.Register(mux)
	call := func(who, method, path, body string, want int) map[string]any {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if who != "" {
			req = req.WithContext(authentication.WithPrincipal(ctx, authentication.Principal{ID: who}))
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: %d %s, want %d", method, path, res.Code, res.Body, want)
		}
		var data map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(res.Body.String(), actor) || strings.Contains(res.Body.String(), viewer) {
			t.Fatalf("unexpected internal identifier: %s", res.Body)
		}
		return data
	}
	const mine = "/api/v1/me/profile"
	const prefs = "/api/v1/me/preferences"
	const profiles = "/api/v1/profiles/"
	update := func(who, h string, visible bool, rev, want int) {
		call(who, "PUT", mine, fmt.Sprintf(`{"handle":%q,"displayName":"Visible name","bio":"Bio","visible":%t,"expectedRevision":%d}`, h, visible, rev), want)
	}
	call("", "GET", mine, "", 401)
	if p := call(actor, "GET", mine, "", 200); p["visible"] != false || p["revision"] != float64(0) {
		t.Fatal(p)
	}
	update(actor, handle, false, 0, 200)
	call(viewer, "GET", profiles+handle, "", 404)
	update(actor, next, true, 1, 200)
	p := call(viewer, "GET", profiles+handle, "", 200)
	if len(p) != 3 || p["handle"] != next || p["bio"] != "Bio" {
		t.Fatal(p)
	}
	call("", "GET", profiles+next, "", 401)
	update(viewer, handle, true, 0, 409)
	update(actor, handle, false, 1, 409)
	update(actor, next, false, 2, 200)
	call(viewer, "GET", profiles+handle, "", 404)
	if p := call(actor, "GET", prefs, "", 200); p["locale"] != "zh-TW" || p["timeZone"] != "Asia/Taipei" {
		t.Fatal(p)
	}
	call(actor, "PATCH", prefs, `{"expectedRevision":0,"locale":"en-US","timeZone":"UTC"}`, 200)
	call(actor, "PATCH", prefs, `{"expectedRevision":1,"timeZone":"Unknown/Zone","locale":"zh-TW"}`, 400)
	call(actor, "PATCH", prefs, `{"expectedRevision":1,"timeZone":"UTC","locale":null}`, 400)
	call(actor, "PATCH", prefs, fmt.Sprintf(`{"expectedRevision":1,"userId":%q,"timeZone":"UTC"}`, viewer), 400)
	call(actor, "PATCH", prefs, `{"expectedRevision":0,"timeZone":"Asia/Taipei"}`, 409)
	p = call(actor, "GET", prefs, "", 200)
	if p["locale"] != "en-US" || p["timeZone"] != "UTC" || p["revision"] != float64(1) {
		t.Fatal(p)
	}
	if p = call(viewer, "GET", prefs, "", 200); p["revision"] != float64(0) {
		t.Fatal(p)
	}
	if out := os.Getenv("MINIAPP_BROWSER_EXPORT"); out != "" {
		t.Setenv("FRONTEND_DIR", out)
		pages := http.NewServeMux()
		if err := browser.Register(pages); err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/session" && r.Method == "POST" {
				w.Header().Set("Content-Type", "application/json")
				if _, err := fmt.Fprintf(w, `{"user":{"userId":%q,"displayName":"Fixture"},"csrfToken":%q,"expiresAt":%q}`, actor, strings.Repeat("c", 43), time.Now().Add(time.Hour).Format(time.RFC3339)); err != nil {
					t.Error(err)
				}
				return
			}
			if strings.HasPrefix(r.URL.Path, "/api/") {
				mux.ServeHTTP(w, r.WithContext(authentication.WithPrincipal(r.Context(), authentication.Principal{ID: actor})))
				return
			}
			pages.ServeHTTP(w, r)
		}))
		defer srv.Close()
		cmd := exec.CommandContext(ctx, "python3", "testdata/profile_browser.py", srv.URL, next)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
	}
}
