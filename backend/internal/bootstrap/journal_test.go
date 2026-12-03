package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/journal"
	journalcomposition "github.com/963sup/line-mini-app-bot/internal/business/journal/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	projectcomposition "github.com/963sup/line-mini-app-bot/internal/business/project/composition"

	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type journalGroups struct {
	cursors []string
	err     error
}

func (g *journalGroups) AllowsGroup(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error) {
	return false, nil
}

func (g *journalGroups) VisibleGroup(context.Context, string, string) (bool, error) {
	return false, nil
}

func (g *journalGroups) VisibleGroupIDs(_ context.Context, actor, cursor string) ([]string, string, error) {
	if actor != "reader" {
		return nil, "", errors.New("unexpected catalog reader")
	}
	g.cursors = append(g.cursors, cursor)
	if g.err != nil {
		return nil, "", g.err
	}
	if cursor == "" {
		return nil, "next", nil
	}
	return nil, "", nil
}

func TestJournalCatalogWiring(t *testing.T) {
	for _, date := range []string{"", "2026-11-22"} {
		t.Run("workDate="+date, func(t *testing.T) {
			groups := &journalGroups{}
			service := newJournals(groups, newRepositoryRuntime(nil, "", repocomposition.Dependencies{}), projectcomposition.New(nil, "", projectcomposition.Dependencies{}))
			page, err := service.List(t.Context(), "reader", journal.Filter{WorkDate: date})
			if err != nil || len(page.Items) != 0 || page.NextCursor != "" {
				t.Fatalf("empty authorized catalog: %+v, %v", page, err)
			}
			if len(groups.cursors) != 2 || groups.cursors[0] != "" || groups.cursors[1] != "next" {
				t.Fatalf("catalog pagination: %v", groups.cursors)
			}
			unavailable := errors.New("catalog unavailable")
			groups.err = unavailable
			if _, err := service.List(t.Context(), "reader", journal.Filter{WorkDate: date}); !errors.Is(err, unavailable) {
				t.Fatalf("catalog error: %v", err)
			}
			if _, err := service.List(t.Context(), "reader", journal.Filter{GroupID: "Caaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}); !errors.Is(err, journal.ErrNotFound) {
				t.Fatalf("denied group: %v", err)
			}
		})
	}
	if service := newJournals(nil, newRepositoryRuntime(nil, "", repocomposition.Dependencies{}), projectcomposition.New(nil, "", projectcomposition.Dependencies{})); service != nil {
		t.Fatal("missing catalog must disable journals")
	}
}

// Retain previously discovered candidates while the transaction authority keeps following membership.
type retainedJournalGroup struct {
	*teamcomposition.RoomCatalog
	groupID string
}

func (g retainedJournalGroup) VisibleGroup(context.Context, string, string) (bool, error) {
	return true, nil
}
func (g retainedJournalGroup) VisibleGroupIDs(context.Context, string, string) ([]string, string, error) {
	return []string{g.groupID}, "", nil
}

func TestJournalTeamCatalogIntegration(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	client, err := firestore.NewClient(ctx, "journal-wiring-test")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	root := client.Collection("channels").NewDoc()
	id := "C" + strings.Repeat("a", 32)
	teamID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	if _, err := root.Collection("teamLineGroups").Doc(id).Set(ctx, map[string]any{"teamId": teamID}); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Collection("teams").Doc(teamID).Set(ctx, map[string]any{"groupId": id, "name": "Team", "status": "ACTIVE"}); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Collection("memberships").Doc(firestorekey.Encode("team", teamID, "reader")).Set(ctx, map[string]any{"userId": "reader", "resourceType": "team", "resourceId": teamID}); err != nil {
		t.Fatal(err)
	}
	member := root.Collection("memberships").Doc(firestorekey.Encode("team", teamID, "reader"))
	catalog := teamcomposition.New(client, root.ID, teamcomposition.Dependencies{TeamMember: func(tx *firestore.Transaction, _ *firestore.DocumentRef, id, _, _, user string) (bool, error) {
		doc, err := tx.Get(member)
		if status.Code(err) == codes.NotFound {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return doc.Data()["userId"] == user && doc.Data()["resourceId"] == id, nil
	}}).Rooms(membershipdb.TeamCandidates)
	service := newJournals(catalog, newRepositoryRuntime(client, root.ID, repocomposition.Dependencies{}), projectcomposition.New(nil, "", projectcomposition.Dependencies{}))
	date := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	entry := journal.Entry{ID: strings.Repeat("b", 32), CreatorID: "reader", CreatedAt: date, Draft: journal.Draft{
		GroupID: id, WorkDate: date, Today: []journal.Work{{Name: "工作", Percent: 40}},
	}}
	payload, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := root.Collection("journalGroups").Doc(id).Collection("entries").Doc(entry.ID).Set(ctx, map[string]any{"payload": string(payload), "order": "2026-11-22/" + entry.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Collection("journalReceipts").Doc(entry.ID).Set(ctx, map[string]any{"groupId": id}); err != nil {
		t.Fatal(err)
	}
	for _, workDate := range []string{"", "2026-11-22"} {
		page, err := service.List(ctx, "reader", journal.Filter{WorkDate: workDate})
		if err != nil || len(page.Items) != 1 || page.Items[0].ID != entry.ID {
			t.Fatalf("workDate %q: %+v, %v", workDate, page, err)
		}
	}
	visible, err := catalog.VisibleGroup(ctx, "reader", id)
	if err != nil || !visible {
		t.Fatalf("expected visible room: %v, %v", visible, err)
	}
	retained := newJournals(retainedJournalGroup{catalog, id}, newRepositoryRuntime(client, root.ID, repocomposition.Dependencies{}), projectcomposition.New(nil, "", projectcomposition.Dependencies{}))
	if entryRead, err := retained.Get(ctx, "reader", entry.ID); err != nil || entryRead.ID != entry.ID {
		t.Fatal("missing authorized detail", err)
	}
	mux := http.NewServeMux()
	journalcomposition.Register(mux, retained, repositoryTestActor("reader"))
	get := func(suffix string, want int, visible bool) {
		t.Helper()
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest("GET", "/api/v1/journals"+suffix, nil))
		if response.Code != want || strings.Contains(response.Body.String(), entry.ID) != visible {
			t.Fatalf("group journal %s: got %d %s", suffix, response.Code, response.Body)
		}
	}
	for _, path := range []string{"", "?groupId=" + id, "/" + entry.ID} {
		get(path, 200, true)
	}
	forged := entry
	forged.GroupID = "C" + strings.Repeat("f", 32)
	mismatch, err := json.Marshal(forged)
	if err != nil {
		t.Fatal(err)
	}
	doc := root.Collection("journalGroups").Doc(id).Collection("entries").Doc(entry.ID)
	if _, err := doc.Update(ctx, []firestore.Update{{Path: "payload", Value: string(mismatch)}}); err != nil {
		t.Fatal(err)
	}
	get("/"+entry.ID, 404, false)
	get("?groupId="+id, 404, false)
	if _, err := doc.Update(ctx, []firestore.Update{{Path: "payload", Value: string(payload)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := member.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	get("/"+entry.ID, 404, false)
	get("?groupId="+id, 404, false)
	get("", 200, false)
	if row, err := retained.Get(ctx, "reader", entry.ID); !errors.Is(err, journal.ErrNotFound) || row.ID != "" {
		t.Fatal("stale detail", err)
	}
	if page, err := retained.List(ctx, "reader", journal.Filter{GroupID: id}); !errors.Is(err, journal.ErrNotFound) || len(page.Items) != 0 {
		t.Fatal("stale group list", err)
	}
	if page, err := retained.List(ctx, "reader", journal.Filter{}); err != nil || len(page.Items) != 0 {
		t.Fatal("stale aggregate list", err)
	}
	page, err := service.List(ctx, "reader", journal.Filter{})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("revoked membership: %+v, %v", page, err)
	}
	if _, err := service.Get(ctx, "reader", entry.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Fatalf("revoked detail: %v", err)
	}
}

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
	service := newJournals(&journalGroups{}, store, projectcomposition.New(nil, "", projectcomposition.Dependencies{}))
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
