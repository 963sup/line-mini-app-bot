package bootstrap

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	identity "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	issue "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
	membership "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	organization "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	repository "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	"github.com/google/uuid"
)

func TestIssueAssigneeSetHTTP(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-issue-assignees")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := db.Collection("channels").NewDoc()
	owner, triager, member, reader, outsider := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	targets := []string{triager, member}
	for range 8 {
		targets = append(targets, uuid.NewString())
	}
	seedRepositoryTestAccounts(t, db, append(slices.Clone(targets), owner, reader, outsider)...)
	active := identity.ActiveAccountLookup(db)
	members := newMembershipStore(db, root.ID, active)
	orgs := organization.New(db, root.ID, organization.Dependencies{ActiveAccount: active, OpenOrganization: membership.OpenOrganization, OrganizationMember: members.OrganizationMember, FormalRoster: membership.OrganizationRoster, ParentIDs: membership.ParentIDs})
	org, err := orgs.Create(ctx, owner, "Field crew")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		return membership.OpenOrganization(tx, root, org, member)
	}); err != nil {
		t.Fatal(err)
	}
	repos := newRepositoryRuntime(db, root.ID, repositoryDependencies(db, root.ID, orgs))
	rid := strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := repos.CreateRepository(ctx, owner, rid, "Site", "ORGANIZATION", org, "site"); err != nil {
		t.Fatal(err)
	}
	grant := func(id string, role auth.RepositoryRole) {
		t.Helper()
		if err := repository.SeedTestCollaboration(t, ctx, db, root.ID, rid, id, role); err != nil {
			t.Fatal(err)
		}
	}
	grant(triager, auth.RoleTriage)
	grant(member, auth.RoleRead)
	grant(reader, auth.RoleRead)
	for _, id := range targets[2:] {
		grant(id, auth.RoleWrite)
	}
	labels, miles := newRepositoryContentStores(repos)
	service := newIssues(labels, miles, repos)
	collection := "/api/v1/repositories/" + rid + "/issues"
	call := func(actor, method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		mux := http.NewServeMux()
		issue.Register(mux, service, repositoryTestActor(actor))
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", uuid.NewString())
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if want != 0 && rec.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, rec.Code, want, rec.Body)
		}
		return rec
	}
	create := call(owner, "POST", collection, `{"title":"Work","body":""}`, 200)
	var created struct{ ID string }
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatal(create.Body, err)
	}
	path := collection + "/" + created.ID
	repo := root.Collection("repositories").Doc(rid)
	ref := repo.Collection("issues").Doc(created.ID)
	snapshot := func() map[string]time.Time {
		t.Helper()
		result := map[string]time.Time{}
		for _, d := range []*firestore.DocumentRef{ref, repo} {
			row, err := d.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			result[d.Path] = row.UpdateTime
		}
		rows, err := ref.Collection("changes").Documents(ctx).GetAll()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			result[row.Ref.Path] = row.UpdateTime
		}
		return result
	}
	patch := func(version int, field string, value any) string {
		body := map[string]any{"title": "Work", "body": "", "state": "open", "expectedVersion": version}
		if field != "" {
			body[field] = value
		}
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	project := func(raw []byte) []string {
		t.Helper()
		var item struct{ AssigneeIDs []string }
		if err := json.Unmarshal(raw, &item); err != nil || item.AssigneeIDs == nil {
			t.Fatalf("missing or null assigneeIds %s: %v", raw, err)
		}
		return item.AssigneeIDs
	}
	persisted := func() []string {
		t.Helper()
		row, err := ref.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := row.Data()["assigneeId"]; ok {
			t.Fatal("legacy assignment persisted")
		}
		var record struct {
			IDs []string `firestore:"assigneeIds"`
		}
		if _, ok := row.Data()["assigneeIds"].([]any); !ok {
			t.Fatalf("stored assigneeIds is not an array: %T", row.Data()["assigneeIds"])
		}
		if err := row.DataTo(&record); err != nil {
			t.Fatalf("missing canonical set: %v %v", record, err)
		}
		return record.IDs
	}
	deny := func(actor string, v int, field string, value any, status int) {
		t.Helper()
		before := snapshot()
		response := call(actor, "PATCH", path, patch(v, field, value), status)
		if !maps.Equal(before, snapshot()) || strings.Contains(response.Body.String(), `"assigneeIds"`) {
			t.Fatalf("denied patch changed data or disclosed current assignments: %s", response.Body)
		}
	}
	if len(persisted()) != 0 {
		t.Fatal("nonempty new issue")
	}
	for _, tc := range []struct {
		name, field string
		value       any
	}{{"null", "assigneeIds", nil}, {"scalar", "assigneeIds", member}, {"malformed", "assigneeIds", []string{"junk"}}, {"legacy", "assigneeId", member}, {"duplicate", "assigneeIds", []string{member, member}}, {"eleven", "assigneeIds", append(slices.Clone(targets), owner)}} {
		t.Run(tc.name, func(t *testing.T) { deny(triager, 1, tc.field, tc.value, 400) })
	}
	deny(reader, 1, "assigneeIds", []string{reader}, 404)
	deny(triager, 1, "assigneeIds", []string{targets[2], reader}, 404)
	deny(triager, 1, "assigneeIds", []string{targets[2], outsider}, 404)
	sorted := slices.Clone(targets)
	slices.Sort(sorted)
	reverse := slices.Clone(sorted)
	slices.Reverse(reverse)
	assigned := call(triager, "PATCH", path, patch(1, "assigneeIds", reverse), 200)
	if !slices.Equal(project(assigned.Body.Bytes()), sorted) || !slices.Equal(persisted(), sorted) {
		t.Fatal("ten-member set was not ordered or persisted")
	}
	before := snapshot()
	call(triager, "PATCH", path, patch(2, "assigneeIds", sorted), 200)
	call(owner, "PATCH", path, patch(2, "", nil), 200)
	if !maps.Equal(before, snapshot()) {
		t.Fatal("equal or omitted set created revision")
	}
	deny(owner, 1, "assigneeIds", []string{}, 409)
	revoked := targets[2]
	session := &deliveryActor{id: triager, beforeDelivery: func() { grant(revoked, "") }}
	delivery := http.NewServeMux()
	issue.Register(delivery, service, session)
	pending := httptest.NewRecorder()
	delivery.ServeHTTP(pending, httptest.NewRequest("GET", path, nil))
	if pending.Code != 404 || strings.Contains(pending.Body.String(), revoked) || strings.Contains(pending.Body.String(), `"assigneeIds"`) {
		t.Fatalf("target lost eligibility during delivery: %d %s", pending.Code, pending.Body)
	}
	visible := slices.DeleteFunc(slices.Clone(sorted), func(id string) bool { return id == revoked })
	if got := project(call(triager, "GET", path, "", 200).Body.Bytes()); !slices.Equal(got, visible) {
		t.Fatalf("revoked target still visible: %v", got)
	}
	if !slices.Equal(persisted(), sorted) {
		t.Fatal("read mutated authoritative set")
	}
	if _, err := repo.Update(ctx, []firestore.Update{{Path: "visibility", Value: "public"}}); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{"", reader} {
		for _, uri := range []string{path, collection} {
			raw := call(actor, "GET", uri, "", 200).Body.String()
			if strings.Contains(raw, "assigneeId") || strings.Contains(raw, member) {
				t.Fatalf("reader saw internal assignments: %s", raw)
			}
		}
	}
	grant(triager, "")
	deny(triager, 2, "assigneeIds", []string{}, 404)
	clear := call(owner, "PATCH", path, patch(2, "assigneeIds", []string{}), 200)
	if len(project(clear.Body.Bytes())) != 0 || len(persisted()) != 0 {
		t.Fatal("clear did not remove entire set")
	}
	call(owner, "GET", path, "", 200)
	t.Run("same version concurrent replacements commit one canonical set", func(t *testing.T) {
		type result struct {
			code int
			id   string
		}
		start := make(chan struct{})
		out := make(chan result, 2)
		before := snapshot()
		for _, candidate := range []string{member, targets[3]} {
			go func() {
				<-start
				resp := call(owner, "PATCH", path, patch(3, "assigneeIds", []string{candidate}), 0)
				out <- result{resp.Code, candidate}
			}()
		}
		close(start)
		a, b := <-out, <-out
		if a.code != 200 {
			a, b = b, a
		}
		if a.code != 200 || b.code != 409 || !slices.Equal(persisted(), []string{a.id}) {
			t.Fatalf("concurrent results: %+v %+v", a, b)
		}
		after := snapshot()
		if len(after) != len(before)+1 || after[ref.Collection("changes").Doc("4").Path].IsZero() {
			t.Fatal("concurrent updates did not create exactly one revision")
		}
	})

}
