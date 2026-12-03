package bootstrap

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"

	"cloud.google.com/go/firestore"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/journal"
	journalcomposition "github.com/963sup/line-mini-app-bot/internal/business/journal/composition"
	projectcomposition "github.com/963sup/line-mini-app-bot/internal/business/project/composition"
)

func TestRepositoryJournalReadRoles(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	client, err := firestore.NewClient(ctx, "demo-journal-roles")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const reader = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	const org = "11111111-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	store := newRepositoryRuntime(client, client.Collection("channels").NewDoc().ID, repocomposition.Dependencies{FormalOwners: func(_ *firestore.Transaction, _ *firestore.DocumentRef, id string) ([]string, error) {
		if id == org {
			return []string{owner}, nil
		}
		return nil, nil
	}})
	service := newJournals(store, projectcomposition.New(nil, "", projectcomposition.Dependencies{}))
	mux := http.NewServeMux()
	journalcomposition.Register(mux, service, repositoryTestActor(reader))
	var ids []string
	var repos []string
	for i, name := range []string{"first", "second"} {
		rid := strings.Repeat([]string{"a", "b"}[i], 32)
		if err := store.CreateRepository(ctx, owner, rid, name, "ORGANIZATION", org, "fixture-"+rid); err != nil {
			t.Fatal(err)
		}
		entry, err := service.Create(ctx, owner, name, journal.Draft{RepositoryID: rid, WorkDate: time.Now().UTC(), Today: []journal.Work{{Name: "journal", Percent: 40}}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, entry.ID)
		repos = append(repos, rid)
	}
	for _, role := range []authorizationdomain.RepositoryRole{"read", "triage", "moderate", "write", "maintain", "admin", ""} {
		if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, repos[0], reader, role); err != nil {
			t.Fatal(err)
		}
		for i, rid := range repos {
			for _, path := range []string{"?repositoryId=" + rid, "/" + ids[i]} {
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/journals"+path, nil))
				want := 404
				if i == 0 && role != "" {
					want = 200
				}
				if rec.Code != want || strings.Contains(rec.Body.String(), ids[i]) != (want == 200) || strings.Contains(rec.Body.String(), ids[1-i]) {
					t.Fatalf("%q %s: %d %s", role, path, rec.Code, rec.Body)
				}
			}
		}
	}
	root := client.Collection("channels").Doc(store.channel)
	snapshot := func() map[string]time.Time {
		t.Helper()
		collections := []*firestore.CollectionRef{root.Collection("journalReceipts")}
		for _, id := range repos {
			collections = append(collections, root.Collection("journalRepositories").Doc(id).Collection("entries"))
		}
		state := map[string]time.Time{}
		for _, coll := range collections {
			rows, err := coll.Documents(ctx).GetAll()
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				state[row.Ref.Path] = row.UpdateTime
			}
		}
		return state
	}
	for _, role := range []authorizationdomain.RepositoryRole{"read", "triage", "moderate", "write", "maintain", "admin", ""} {
		t.Run("publish-"+string(role), func(t *testing.T) {
			if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, repos[0], reader, role); err != nil {
				t.Fatal(err)
			}
			publish := func(repo, source, key string, want int) string {
				t.Helper()
				work := `{"name":"鋪設","completionPercent":40}`
				if source != "" {
					work = fmt.Sprintf(`{"name":"鋪設","completionPercent":40,"reference":{"type":"repository","id":%q}}`, source)
				}
				body := fmt.Sprintf(`{"repositoryId":%q,"workDate":"2026-11-18","personnel":{"control":[],"management":[],"workers":[]},"todayItems":[%s],"tomorrowItems":[]}`, repo, work)
				req := httptest.NewRequest(http.MethodPost, "/api/v1/journals", strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Idempotency-Key", key)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				if rec.Code != want {
					t.Fatalf("publish: got %d, want %d: %s", rec.Code, want, rec.Body)
				}
				return rec.Body.String()
			}
			key := "journal-role-publish-" + string(role)
			before := snapshot()
			publish(repos[1], "", key, http.StatusNotFound)
			publish(repos[0], repos[1], key, http.StatusNotFound)
			if !reflect.DeepEqual(before, snapshot()) {
				t.Fatal("cross-repository publication changed a journal or receipt")
			}
			canPublish := role == authorizationdomain.RoleWrite || role == authorizationdomain.RoleMaintain || role == authorizationdomain.RoleAdmin
			if canPublish {
				created := publish(repos[0], "", key, http.StatusCreated)
				if len(snapshot()) != len(before)+2 {
					t.Fatal("publication did not create exactly one entry and receipt")
				}
				stable := snapshot()
				if replay := publish(repos[0], "", key, http.StatusCreated); replay != created || !reflect.DeepEqual(stable, snapshot()) {
					t.Fatal("publication replay changed the response, entry or receipt")
				}
			} else {
				publish(repos[0], "", key, http.StatusNotFound)
				if !reflect.DeepEqual(before, snapshot()) {
					t.Fatal("denied publication changed a journal or receipt")
				}
			}
			stable := snapshot()
			repo := root.Collection("repositories").Doc(repos[0])
			if _, err := repo.Update(ctx, []firestore.Update{{Path: "status", Value: "INACTIVE"}}); err != nil {
				t.Fatal(err)
			}
			publish(repos[0], "", key, http.StatusNotFound)
			if _, err := repo.Update(ctx, []firestore.Update{{Path: "status", Value: "ACTIVE"}}); err != nil {
				t.Fatal(err)
			}
			if err := repocomposition.SeedTestCollaboration(t, ctx, store.client, store.channel, repos[0], reader, ""); err != nil {
				t.Fatal(err)
			}
			publish(repos[0], "", key, http.StatusNotFound)
			publish(repos[0], "", key+"-new", http.StatusNotFound)
			if !reflect.DeepEqual(stable, snapshot()) {
				t.Fatal("inactive or revoked publication changed a journal or receipt")
			}
		})
	}
}
