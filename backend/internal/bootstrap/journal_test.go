package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	authorizationdomain "github.com/963sup/line-mini-app-bot/internal/business/authorization/domain"
	journalhttp "github.com/963sup/line-mini-app-bot/internal/business/journal/adapter/http"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	firestorekey "github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"

	"cloud.google.com/go/firestore"
	teamdb "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/firestore"

	journaldto "github.com/963sup/line-mini-app-bot/internal/business/journal/application/dto"
	journalentity "github.com/963sup/line-mini-app-bot/internal/business/journal/domain/entity"
	projectdb "github.com/963sup/line-mini-app-bot/internal/business/project/adapter/firestore"
	projectapp "github.com/963sup/line-mini-app-bot/internal/business/project/application"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	teamdto "github.com/963sup/line-mini-app-bot/internal/business/team/application/dto"
	teamentity "github.com/963sup/line-mini-app-bot/internal/business/team/domain/entity"
)

type journalGroups struct {
	cursors []string
	err     error
}

func (g *journalGroups) AllowsGroup(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error) {
	return false, nil
}

func (g *journalGroups) Get(context.Context, string, string) (teamentity.Group, error) {
	return teamentity.Group{}, teamentity.ErrNotFound
}

func (g *journalGroups) List(_ context.Context, actor, cursor string) (teamdto.Page, error) {
	if actor != "reader" {
		return teamdto.Page{}, teamentity.ErrNotFound
	}
	g.cursors = append(g.cursors, cursor)
	if g.err != nil {
		return teamdto.Page{}, g.err
	}
	if cursor == "" {
		return teamdto.Page{NextCursor: "next"}, nil
	}
	return teamdto.Page{}, nil
}

func TestJournalCatalogWiring(t *testing.T) {
	for _, date := range []string{"", "2026-11-22"} {
		t.Run("workDate="+date, func(t *testing.T) {
			groups := &journalGroups{}
			service := newJournals(groups, &repodb.Store{}, &repoapp.Service{}, &projectapp.Service{}, &projectdb.Store{})
			page, err := service.List(t.Context(), "reader", journaldto.Filter{WorkDate: date})
			if err != nil || len(page.Items) != 0 || page.NextCursor != "" {
				t.Fatalf("empty authorized catalog: %+v, %v", page, err)
			}
			if len(groups.cursors) != 2 || groups.cursors[0] != "" || groups.cursors[1] != "next" {
				t.Fatalf("catalog pagination: %v", groups.cursors)
			}
			unavailable := errors.New("catalog unavailable")
			groups.err = unavailable
			if _, err := service.List(t.Context(), "reader", journaldto.Filter{WorkDate: date}); !errors.Is(err, unavailable) {
				t.Fatalf("catalog error: %v", err)
			}
			if _, err := service.List(t.Context(), "reader", journaldto.Filter{GroupID: "Caaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}); !errors.Is(err, journalentity.ErrNotFound) {
				t.Fatalf("denied group: %v", err)
			}
		})
	}
	if service := newJournals(nil, &repodb.Store{}, &repoapp.Service{}, &projectapp.Service{}, &projectdb.Store{}); service != nil {
		t.Fatal("missing catalog must disable journals")
	}
}

// Retain previously discovered candidates while the transaction authority keeps following membership.
type retainedJournalGroup struct {
	teamdb.GroupCatalog
	group teamentity.Group
}

func (g retainedJournalGroup) Get(context.Context, string, string) (teamentity.Group, error) {
	return g.group, nil
}
func (g retainedJournalGroup) List(context.Context, string, string) (teamdto.Page, error) {
	return teamdto.Page{Items: []teamentity.Group{g.group}}, nil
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
	catalog := teamdb.GroupCatalog{Candidates: membershipdb.TeamCandidates, Store: teamdb.Store{DB: client, Channel: root.ID, TeamMember: func(tx *firestore.Transaction, _ *firestore.DocumentRef, id, _, _, user string) (bool, error) {
		doc, err := tx.Get(member)
		if status.Code(err) == codes.NotFound {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return doc.Data()["userId"] == user && doc.Data()["resourceId"] == id, nil
	}}}
	service := newJournals(catalog, &repodb.Store{Client: client, ChannelID: root.ID}, &repoapp.Service{}, &projectapp.Service{}, &projectdb.Store{})
	date := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	entry := journalentity.Entry{ID: strings.Repeat("b", 32), CreatorID: "reader", CreatedAt: date, Draft: journalentity.Draft{
		GroupID: id, WorkDate: date, Today: []journalentity.Work{{Name: "工作", Percent: 40}},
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
		page, err := service.List(ctx, "reader", journaldto.Filter{WorkDate: workDate})
		if err != nil || len(page.Items) != 1 || page.Items[0].ID != entry.ID {
			t.Fatalf("workDate %q: %+v, %v", workDate, page, err)
		}
	}
	visible, err := catalog.Get(ctx, "reader", id)
	if err != nil {
		t.Fatal(err)
	}
	retained := newJournals(retainedJournalGroup{catalog, visible}, &repodb.Store{Client: client, ChannelID: root.ID}, &repoapp.Service{}, &projectapp.Service{}, &projectdb.Store{})
	if entryRead, err := retained.Get(ctx, "reader", entry.ID); err != nil || entryRead.ID != entry.ID {
		t.Fatal("missing authorized detail", err)
	}
	mux := http.NewServeMux()
	journalhttp.Register(mux, retained, repositoryTestActor("reader"))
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
	if row, err := retained.Get(ctx, "reader", entry.ID); !errors.Is(err, journalentity.ErrNotFound) || row.ID != "" {
		t.Fatal("stale detail", err)
	}
	if page, err := retained.List(ctx, "reader", journaldto.Filter{GroupID: id}); !errors.Is(err, journalentity.ErrNotFound) || len(page.Items) != 0 {
		t.Fatal("stale group list", err)
	}
	if page, err := retained.List(ctx, "reader", journaldto.Filter{}); err != nil || len(page.Items) != 0 {
		t.Fatal("stale aggregate list", err)
	}
	page, err := service.List(ctx, "reader", journaldto.Filter{})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("revoked membership: %+v, %v", page, err)
	}
	if _, err := service.Get(ctx, "reader", entry.ID); !errors.Is(err, journalentity.ErrNotFound) {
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
	store := &repodb.Store{Client: client, ChannelID: client.Collection("channels").NewDoc().ID, FormalOwner: func(_ *firestore.Transaction, _ *firestore.DocumentRef, id string) (string, error) {
		if id == org {
			return owner, nil
		}
		return "", nil
	}}
	service := newJournals(&journalGroups{}, store, &repoapp.Service{Store: store}, &projectapp.Service{}, &projectdb.Store{})
	mux := http.NewServeMux()
	journalhttp.Register(mux, service, repositoryTestActor(reader))
	var ids []string
	var repos []string
	for i, name := range []string{"first", "second"} {
		rid := strings.Repeat([]string{"a", "b"}[i], 32)
		if err := store.CreateRepository(ctx, owner, rid, name, "ORGANIZATION", org); err != nil {
			t.Fatal(err)
		}
		entry, err := service.Create(ctx, owner, name, journalentity.Draft{RepositoryID: rid, WorkDate: time.Now().UTC(), Today: []journalentity.Work{{Name: "journal", Percent: 40}}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, entry.ID)
		repos = append(repos, rid)
	}
	for _, role := range []authorizationdomain.RepositoryRole{"read", "triage", "moderate", "write", "maintain", "admin", ""} {
		if err := store.SetCollaboration(ctx, repos[0], owner, reader, role); err != nil {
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
}
