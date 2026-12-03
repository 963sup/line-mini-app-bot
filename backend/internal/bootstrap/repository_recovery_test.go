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
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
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

	t.Run("expired restore hides listing and preserves state and receipts", func(t *testing.T) {
		expiredID := strings.ReplaceAll(uuid.NewString(), "-", "")
		if err := repos.CreateRepository(ctx, owner, expiredID, "Expired", "USER", owner, "expired"); err != nil {
			t.Fatal(err)
		}
		expiredPath := "/api/v1/repositories/" + expiredID
		fullName := fmt.Sprintf(`{"fullName":"%s/expired","expectedVersion":1}`, owner)
		call(owner, "DELETE", expiredPath, fullName, 204)
		ref := root.Collection("repositories").Doc(expiredID)
		deleted := time.Now().UTC().Add(-91 * 24 * time.Hour)
		if _, err := ref.Update(ctx, []firestore.Update{{Path: "deletedAt", Value: deleted}, {Path: "restoreUntil", Value: deleted.Add(90 * 24 * time.Hour)}}); err != nil {
			t.Fatal(err)
		}
		before, err := ref.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		receipts, err := ref.Collection("changes").Documents(ctx).GetAll()
		if err != nil {
			t.Fatal(err)
		}
		if body := call(owner, "GET", listing, "", 200); strings.Contains(body, expiredID) {
			t.Fatal("expired entry disclosed")
		}
		call(owner, "POST", expiredPath+"/restore", `{"slug":"expired","expectedVersion":2}`, 409)
		call(owner, "GET", expiredPath, "", 404)
		after, err := ref.Get(ctx)
		if err != nil || !after.UpdateTime.Equal(before.UpdateTime) {
			t.Fatalf("rejected restore mutated repository: %v", err)
		}
		current, err := ref.Collection("changes").Documents(ctx).GetAll()
		if err != nil || len(current) != len(receipts) {
			t.Fatalf("rejected restore created receipt: %v", err)
		}
	})
	if out := os.Getenv("MINIAPP_BROWSER_EXPORT"); out != "" {
		t.Run("Chromium owner deletes and restores", func(t *testing.T) {
			t.Setenv("FRONTEND_DIR", out)
			mux := http.NewServeMux()
			repocomposition.Register(mux, repos.Repositories, repositoryTestActor(owner))
			mux.HandleFunc("GET /api/v1/miniapp/config", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if _, err := fmt.Fprint(w, `{"liffId":"fixture"}`); err != nil {
					t.Error(err)
				}
			})
			mux.HandleFunc("POST /api/v1/session", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if _, err := fmt.Fprintf(w, `{"user":{"userId":%q,"displayName":"Owner"},"csrfToken":%q,"expiresAt":%q}`, owner, strings.Repeat("c", 43), time.Now().UTC().Add(time.Hour).Format(time.RFC3339)); err != nil {
					t.Error(err)
				}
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

func TestRepositoryOwnershipProjectionBeforeDelivery(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-repository-owner-projection")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	owner, other := uuid.NewString(), uuid.NewString()
	seedRepositoryTestAccounts(t, db, owner, other)
	repos := newRepositoryRuntime(db, root.ID, repositoryDependencies(db, root.ID, orgcomposition.New(db, root.ID, orgcomposition.Dependencies{ParentIDs: membershipdb.ParentIDs})))
	for _, tc := range []struct{ name, method, suffix, body string }{
		{"getRepository", "GET", "", ""},
		{"listRepositories", "GET", "", ""},
		{"resolveRepository", "GET", "", ""},
		{"updateRepositoryAddress", "PATCH", "", `{"address":{"countryCode":"TW","postalCode":"100","addressLine":"Private site"},"expectedVersion":1}`},
		{"renameRepository", "PATCH", "/name", `{"name":"Renamed site","slug":"renamed","expectedVersion":1}`},
		{"setRepositoryArchive", "PUT", "/archive", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := strings.ReplaceAll(uuid.NewString(), "-", "")
			if err := repos.CreateRepository(ctx, owner, id, "Hidden site", "USER", owner, id); err != nil {
				t.Fatal(err)
			}
			actor := &deliveryActor{id: owner}
			mux := http.NewServeMux()
			repocomposition.Register(mux, repos.Repositories, actor)
			base := "/api/v1/repositories/" + id
			path := base + tc.suffix
			body := tc.body
			switch tc.name {
			case "listRepositories":
				path = "/api/v1/repositories"
			case "resolveRepository":
				path = "/api/v1/owners/user/" + owner + "/repositories/" + id
			case "setRepositoryArchive":
				body = fmt.Sprintf(`{"archived":true,"expectedVersion":1,"fullName":%q,"reason":"Private reason"}`, owner+"/"+id)
			}
			send := func(method, path, body string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, req)
				return w
			}
			if tc.name == "getRepository" {
				if err := repocomposition.SeedTestCollaboration(t, ctx, db, root.ID, id, other, "write"); err != nil {
					t.Fatal(err)
				}
				actor.id = other
				response := send("GET", base, "")
				if response.Code != 200 || !strings.Contains(response.Body.String(), `"canDelete":false`) {
					t.Fatalf("direct writer projection: %d %s", response.Code, response.Body)
				}
				command := fmt.Sprintf(`{"fullName":"%s/%s","expectedVersion":1}`, owner, id)
				if denied := send("DELETE", base, command); denied.Code != 404 {
					t.Fatalf("direct writer delete: %d %s", denied.Code, denied.Body)
				}
				actor.id = owner
			}
			if tc.method == "GET" {
				response := send(tc.method, path, body)
				if response.Code != 200 || !strings.Contains(response.Body.String(), `"canDelete":true`) {
					t.Fatalf("owner projection: %d %s", response.Code, response.Body)
				}
			}
			actor.checks = 0
			actor.beforeDelivery = func() { actor.id = other }
			response := send(tc.method, path, body)
			raw := response.Body.String()
			if actor.checks != 2 || response.Code != 403 || strings.Contains(raw, id) || strings.Contains(raw, "canDelete") || strings.Contains(raw, "Private") || strings.Contains(raw, "site") {
				t.Fatalf("switched actor received %d %s (checks %d)", response.Code, raw, actor.checks)
			}
			actor.checks = 0
			actor.id = owner
			actor.beforeDelivery = nil
			after := send("GET", base, "")
			version := 1
			if tc.method != "GET" {
				version = 2
			}
			if after.Code != 200 || !strings.Contains(after.Body.String(), fmt.Sprintf(`"version":%d`, version)) || !strings.Contains(after.Body.String(), `"canDelete":true`) {
				t.Fatalf("post-delivery state: %d %s", after.Code, after.Body)
			}
		})
	}
}
