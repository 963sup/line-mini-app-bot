package bootstrap

import (
	"fmt"
	"github.com/963sup/line-mini-app-bot/internal/transport/http/browser"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	"github.com/google/uuid"
)

func TestRepositoryRecoveryHTTP(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-repository-recovery-http")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	owner, guest := uuid.NewString(), uuid.NewString()
	seedRepositoryTestAccounts(t, db, owner, guest)
	id := strings.ReplaceAll(uuid.NewString(), "-", "")
	repos := newRepositoryRuntime(db, root.ID, repositoryDependencies(db, root.ID, orgcomposition.New(db, root.ID, orgcomposition.Dependencies{})))
	if err := repos.CreateRepository(ctx, owner, id, "Site", "USER", owner, "site"); err != nil {
		t.Fatal(err)
	}
	resource := "/api/v1/repositories/" + id
	listing := "/api/v1/owners/USER/" + owner + "/deleted-repositories"
	call := func(actor, method, path, body string, expect int) string {
		t.Helper()
		mux := http.NewServeMux()
		repocomposition.Register(mux, repos.Repositories, repositoryTestActor(actor))
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != expect {
			t.Fatalf("%s %s expected %d, got %d %s", method, path, expect, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if detail := call(owner, "GET", resource, "", 200); !strings.Contains(detail, `"canDelete":true`) {
		t.Fatalf("absent ownership capability: %s", detail)
	}
	command := fmt.Sprintf(`{"fullName":"%s/site","expectedVersion":1}`, owner)
	call(guest, "DELETE", resource, command, 404)
	call(owner, "DELETE", resource, command, 204)
	call(owner, "GET", resource, "", 404)
	call(guest, "GET", listing, "", 404)
	result := call(owner, "GET", listing, "", 200)
	if !strings.Contains(result, id) || !strings.Contains(result, "restoreUntil") {
		t.Fatalf("recoverable repository missing %s", result)
	}
	call(guest, "POST", resource+"/restore", `{"slug":"site","expectedVersion":2}`, 404)
	call(owner, "POST", resource+"/restore", `{"slug":"site","expectedVersion":2}`, 204)
	call(owner, "GET", resource, "", 200)
	call(guest, "GET", resource, "", 404)
	if result = call(owner, "GET", listing, "", 200); strings.Contains(result, id) {
		t.Fatalf("restored repository still listed: %s", result)
	}

	if out := os.Getenv("MINIAPP_BROWSER_EXPORT"); out != "" {
		t.Run("Chromium owner deletes and restores", func(t *testing.T) {
			t.Setenv("FRONTEND_DIR", out)
			mux := http.NewServeMux()
			repocomposition.Register(mux, repos.Repositories, repositoryTestActor(owner))
			mux.HandleFunc("GET /api/v1/miniapp/config", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"liffId":"fixture"}`)
			})
			mux.HandleFunc("POST /api/v1/session", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"user":{"userId":%q,"displayName":"Owner"},"csrfToken":%q,"expiresAt":%q}`, owner, strings.Repeat("c", 43), time.Now().UTC().Add(time.Hour).Format(time.RFC3339))
			})
			if err := browser.Register(mux); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewTLSServer(mux)
			defer server.Close()
			cmd := exec.CommandContext(t.Context(), "python3", "testdata/repository_recovery_browser.py", server.URL, id, owner)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("browser: %v %s", err, out)
			}
		})
	}
}
