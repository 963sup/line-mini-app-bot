package application_test

import (
	"context"
	"errors"
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
	"strings"
	"testing"

	projectapp "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application"

	projectApplicationPort "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/port"

	projectApplicationDto "github.com/963sup/line-mini-app-bot/internal/business/project/internal/application/dto"
	projectDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/project/internal/domain/entity"
)

type organizationAccess struct{ denied bool }

func (s *organizationAccess) authorize(_ context.Context, actor, id string) error {
	if s.denied || actor == "outsider" {
		return projectcontract.ErrNotFound
	}
	return nil
}

type sources struct {
	denied bool
	space  string
}

func (s *sources) Authorize(_ context.Context, a, id, kind, owner string) (projectDomainEntity.Source, error) {
	if s.denied || a == "outsider" || owner != "" && owner != s.space {
		return projectDomainEntity.Source{}, projectcontract.ErrNotFound
	}
	return projectDomainEntity.Source{ID: id, OwnerID: s.space}, nil
}

type store struct {
	listAccess func(string, string) error
	item       projectDomainEntity.Project
	progress   int
}

func (s *store) List(_ context.Context, scope projectApplicationPort.Scope, _ string, _ string) (projectApplicationDto.Page, error) {
	if s.listAccess != nil {
		if err := s.listAccess(scope.Actor, scope.OwnerID); err != nil {
			return projectApplicationDto.Page{}, err
		}
	}
	return projectApplicationDto.Page{Items: []projectDomainEntity.Project{s.item}}, nil
}

func (s *store) Get(_ context.Context, scope projectApplicationPort.Scope, _ string) (projectDomainEntity.Project, error) {
	if scope.OwnerID != s.item.OwnerID || scope.OwnerType == "user" && scope.Actor != scope.OwnerID {
		return projectDomainEntity.Project{}, projectcontract.ErrNotFound
	}
	return s.item, nil
}

func (s *store) Create(_ context.Context, r projectApplicationPort.Scope, a, k string, c projectDomainEntity.Content) (projectDomainEntity.Project, error) {
	s.item = projectDomainEntity.Project{ID: strings.Repeat("2", 32), OwnerID: r.OwnerID, DefaultRepositoryID: c.SourceRepositoryID, ViewerID: a, ViewerRole: projectDomainEntity.Write, CreatorID: a, Title: c.Title, Body: c.Body, Version: 1}
	return s.item, nil
}

func (s *store) RunUpdate(_ context.Context, _ projectApplicationPort.Scope, _ string, update func(projectApplicationPort.UpdateWork) error) (projectDomainEntity.Project, error) {
	if err := update(metadataWork{store: s}); err != nil {
		return projectDomainEntity.Project{}, err
	}
	return s.item, nil
}

type metadataWork struct {
	projectApplicationPort.UpdateWork
	store *store
}

func (w metadataWork) Current() (projectDomainEntity.Project, error) { return w.store.item, nil }

func (w metadataWork) Save(_ string, _, updated projectDomainEntity.Project, _ projectApplicationPort.UpdateWrites) error {
	w.store.item = updated
	return nil
}

func (s *store) ListItems(context.Context, projectApplicationPort.Scope, string, string, string) (projectDomainEntity.ItemPage, error) {
	return projectDomainEntity.ItemPage{}, nil
}

func (s *store) ChangeItem(context.Context, projectApplicationPort.Scope, string, string, string, bool, int64) (projectDomainEntity.Project, error) {
	return s.item, nil
}

func (s *store) Progress(context.Context, projectApplicationPort.Scope, *projectDomainEntity.Project) error {
	s.progress++
	return nil
}

func TestOrganizationProjectMetadataSurvivesSourceDenial(t *testing.T) {
	ctx := context.Background()
	gid := "11111111-1111-4111-8111-111111111111"
	rid := strings.Repeat("3", 32)
	pid := strings.Repeat("2", 32)
	ss := &organizationAccess{}
	src := &sources{space: gid}
	st := &store{item: projectDomainEntity.Project{ID: pid, OwnerID: gid, DefaultRepositoryID: rid, ViewerID: "owner", ViewerRole: projectDomainEntity.Write, CreatorID: "owner", Title: "own metadata", LinkedRepositoryIDs: []string{rid}, Version: 1}}
	st.listAccess = func(actor, org string) error { return ss.authorize(ctx, actor, org) }
	svc := &projectapp.Service{AuthorizeOrganization: ss.authorize, Sources: src, Store: st}
	if _, err := svc.Create(ctx, "owner", "organization", "55555555-5555-4555-8555-555555555555", "cross-space-key-0001", projectDomainEntity.Content{Title: "must reject foreign source", SourceRepositoryID: rid}); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatalf("organization membership must not authorize another organization source: %v", err)
	}
	src.denied = true
	got, e := svc.Get(ctx, "owner", "organization", gid, pid)
	if e != nil || got.Title != "own metadata" || got.SourceAvailable || got.DefaultRepositoryID != "" || len(got.LinkedRepositoryIDs) != 0 || st.progress != 0 {
		t.Fatalf("own metadata must survive source denial without progress: %+v %v calls=%d", got, e, st.progress)
	}
	page, e := svc.List(ctx, "owner", "organization", gid, "")
	if e != nil || len(page.Items) != 1 || page.Items[0].SourceAvailable {
		t.Fatalf("organization list must remain own metadata: %+v %v", page, e)
	}
	if _, e = svc.ListItems(ctx, "owner", "organization", gid, pid, ""); !errors.Is(e, projectcontract.ErrNotFound) {
		t.Fatalf("source item read must deny after source revoke: %v", e)
	}
	if _, e = svc.ChangeItem(ctx, "owner", "organization", gid, pid, strings.Repeat("4", 32), true, 1); !errors.Is(e, projectcontract.ErrNotFound) {
		t.Fatalf("source item mutation must deny after revoke: %v", e)
	}
	_, e = svc.Update(ctx, "owner", "organization", gid, pid, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: "edited own metadata"}, ExpectedVersion: 1})
	if e != nil {
		t.Fatalf("own metadata update must not require source: %v", e)
	}
	if _, e = svc.Update(ctx, "member", "organization", gid, pid, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: "forbidden"}, ExpectedVersion: 2}); !errors.Is(e, projectDomainEntity.ErrForbidden) {
		t.Fatalf("member cannot manage another Project: %v", e)
	}
	ss.denied = true
	src.denied = false
	if _, e = svc.List(ctx, "owner", "organization", gid, ""); !errors.Is(e, projectcontract.ErrNotFound) {
		t.Fatalf("revocation must deny owner access: %v", e)
	}
	if _, e = svc.List(ctx, "owner", "organization", rid, ""); !errors.Is(e, projectcontract.ErrNotFound) {
		t.Fatalf("source access cannot grant owner access: %v", e)
	}
}

type progressFailureStore struct {
	store
	failure error
}

func (s *progressFailureStore) Progress(_ context.Context, _ projectApplicationPort.Scope, v *projectDomainEntity.Project) error {
	v.IssueCount, v.CompletedIssueCount = 7, 2
	return s.failure
}

func TestSourceHydrationFailurePreservesCanonicalMetadata(t *testing.T) {
	ctx := context.Background()
	gid, rid, pid := "11111111-1111-4111-8111-111111111111", strings.Repeat("3", 32), strings.Repeat("2", 32)
	hydration := errors.Join(projectDomainEntity.ErrSourceUnavailable, projectDomainEntity.ErrUnavailable)
	for _, operation := range []string{"get", "list", "update"} {
		t.Run(operation, func(t *testing.T) {
			st := &progressFailureStore{store: store{item: projectDomainEntity.Project{ID: pid, OwnerID: gid, DefaultRepositoryID: rid, ViewerID: "owner", ViewerRole: projectDomainEntity.Write, CreatorID: "owner", Title: "owned metadata", Version: 1}}, failure: hydration}
			svc := &projectapp.Service{AuthorizeOrganization: (&organizationAccess{}).authorize, Sources: &sources{space: gid}, Store: st}
			var got projectDomainEntity.Project
			var err error
			switch operation {
			case "get":
				got, err = svc.Get(ctx, "owner", "organization", gid, pid)
			case "list":
				var page projectApplicationDto.Page
				page, err = svc.List(ctx, "owner", "organization", gid, "")
				if len(page.Items) != 1 {
					t.Fatalf("own Project disappeared: %+v %v", page, err)
				}
				got = page.Items[0]
			case "update":
				got, err = svc.Update(ctx, "owner", "organization", gid, pid, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: "owned metadata"}, ExpectedVersion: 1})
			}
			if err != nil || got.ID != pid || got.Title != "owned metadata" || got.SourceAvailable || got.IssueCount != 0 || got.CompletedIssueCount != 0 {
				t.Fatalf("source hydration must not hide metadata or expose partial counts: %+v %v", got, err)
			}
		})
	}
	st := &progressFailureStore{store: store{item: projectDomainEntity.Project{ID: pid, OwnerID: gid, DefaultRepositoryID: rid, ViewerID: "owner", ViewerRole: projectDomainEntity.Write, CreatorID: "owner", Title: "before", Version: 1}}, failure: context.DeadlineExceeded}
	svc := &projectapp.Service{AuthorizeOrganization: (&organizationAccess{}).authorize, Sources: &sources{space: gid}, Store: st}
	updated, err := svc.Update(ctx, "owner", "organization", gid, pid, projectDomainEntity.Update{Content: projectDomainEntity.Content{Title: "after"}, ExpectedVersion: 1})
	if err != nil || updated.Version != 2 || st.item.Title != "after" || updated.SourceAvailable || updated.IssueCount != 0 || updated.CompletedIssueCount != 0 {
		t.Fatalf("committed own metadata update reported failure: %+v %v", updated, err)
	}
}

func TestOwnStorageAndCancellationErrorsPropagate(t *testing.T) {
	gid, rid, pid := "11111111-1111-4111-8111-111111111111", strings.Repeat("3", 32), strings.Repeat("2", 32)
	for _, failure := range []error{projectDomainEntity.ErrUnavailable, projectcontract.ErrNotFound, context.Canceled, context.DeadlineExceeded, errors.Join(projectDomainEntity.ErrSourceUnavailable, context.Canceled), errors.Join(projectDomainEntity.ErrSourceUnavailable, context.DeadlineExceeded)} {
		st := &progressFailureStore{store: store{item: projectDomainEntity.Project{ID: pid, OwnerID: gid, DefaultRepositoryID: rid, Title: "own", Version: 1}}, failure: failure}
		svc := &projectapp.Service{AuthorizeOrganization: (&organizationAccess{}).authorize, Sources: &sources{space: gid}, Store: st}
		if _, err := svc.Get(context.Background(), "owner", "organization", gid, pid); !errors.Is(err, failure) {
			t.Fatalf("own storage or cancellation error swallowed: %v => %v", failure, err)
		}
	}
}

func (s *store) ListReferences(context.Context, projectApplicationPort.Scope, string, string, string, bool) (projectApplicationDto.ReferencePage, error) {
	return projectApplicationDto.ReferencePage{}, nil
}

func (s *store) ChangeReference(context.Context, projectApplicationPort.Scope, string, string, projectDomainEntity.Reference, bool, int64) (projectDomainEntity.Project, error) {
	return projectDomainEntity.Project{}, nil
}

func TestRejectNonOwnerProjectScopes(t *testing.T) {
	for _, id := range []string{strings.Repeat("a", 32), "C" + strings.Repeat("a", 32)} {
		st := &store{}
		svc := projectapp.Service{Sources: &sources{}, Store: st}
		_, err := svc.Create(t.Context(), "owner", "organization", id, "invalid-owner-001", projectDomainEntity.Content{Title: "project"})
		if !errors.Is(err, projectcontract.ErrNotFound) || st.item.ID != "" {
			t.Fatal(id, err)
		}
	}
}

func (s *store) Inspections(context.Context, projectApplicationPort.Scope, string, string, string) ([]projectDomainEntity.InspectionSubmission, error) {
	return nil, nil
}

func TestPersonalProjectOwner(t *testing.T) {
	owner := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	other := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	svc := &projectapp.Service{Sources: &sources{space: owner}, Store: &store{}}
	ctx := context.Background()
	project, err := svc.Create(ctx, owner, "user", owner, "personal-project-0001", projectDomainEntity.Content{Title: "個人專案", SourceRepositoryID: strings.Repeat("c", 32)})
	if err != nil || project.OwnerID != owner {
		t.Fatalf("create personal project: %+v %v", project, err)
	}
	if _, err = svc.Get(ctx, other, "user", owner, project.ID); !errors.Is(err, projectcontract.ErrNotFound) {
		t.Fatalf("foreign personal owner: %v", err)
	}
}

func TestOrganizationScopeRequiresCurrentQualification(t *testing.T) {
	org := "11111111-1111-4111-8111-111111111111"
	repositoryID := strings.Repeat("f", 32)
	eligible := true
	svc := projectapp.Service{Sources: &sources{space: org}, Store: &store{listAccess: func(actor, owner string) error {
		if actor != "reader" || owner != org || !eligible {
			return projectcontract.ErrNotFound
		}
		return nil
	}}}
	if _, err := svc.List(t.Context(), "reader", "organization", org, ""); err != nil {
		t.Fatalf("permitted organization scope: %v", err)
	}
	eligible = false
	for _, scope := range []string{org, repositoryID} {
		if _, err := svc.List(t.Context(), "reader", "organization", scope, ""); !errors.Is(err, projectcontract.ErrNotFound) {
			t.Fatalf("revoked scope %s: %v", scope, err)
		}
	}
}

type visibleSources map[string]bool

func (visible visibleSources) Authorize(_ context.Context, _, id, _, _ string) (projectDomainEntity.Source, error) {
	if !visible[id] {
		return projectDomainEntity.Source{}, projectcontract.ErrNotFound
	}
	return projectDomainEntity.Source{ID: id}, nil
}

func TestProjectShowsOnlyCurrentlyReadableRepositoryLinks(t *testing.T) {
	owner := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	a, b, pid := strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32)
	grants := visibleSources{a: true, b: true}
	st := &store{item: projectDomainEntity.Project{
		ID: pid, OwnerID: owner, DefaultRepositoryID: a, LinkedRepositoryIDs: []string{a, b},
	}}
	svc := projectapp.Service{Sources: grants, Store: st}
	for _, revoked := range []bool{false, true} {
		grants[a] = !revoked
		result, err := svc.Get(t.Context(), owner, "user", owner, pid)
		if err != nil {
			t.Fatal(err)
		}
		if revoked {
			if result.DefaultRepositoryID != "" || result.SourceAvailable || len(result.LinkedRepositoryIDs) != 1 || result.LinkedRepositoryIDs[0] != b {
				t.Fatalf("after revocation: %+v", result)
			}
		} else if result.DefaultRepositoryID != a || !result.SourceAvailable || len(result.LinkedRepositoryIDs) != 2 {
			t.Fatalf("before revocation: %+v", result)
		}
	}
}
