package firestore

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	objectapp "github.com/963sup/line-mini-app-bot/internal/business/object/application"
	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/template"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type templateRepositories struct {
	r      repositorydto.ContentScope
	denied bool
}

func (p *templateRepositories) ContentScope(context.Context, string, string) (repositorydto.ContentScope, error) {
	if p.denied {
		return repositorydto.ContentScope{}, repositoryentity.ErrNotFound
	}
	return p.r, nil
}

func TestEmulatorTemplateClosedLoop(t *testing.T) {
	ctx, store, r := emulatorStore(t)
	repos := &templateRepositories{r: r}
	service := objectapp.Service{Repositories: repos, Store: store, Templates: store}
	input := objectdto.TemplateCreation{Name: "工程範本", Nodes: []template.Node{{ID: "leaf", ParentID: "child", Name: "子工序", Type: "work", Quantity: "2.0", Unit: "組"}, {ID: "root", Name: "工程"}, {ID: "child", ParentID: "root", Name: "工序"}}}
	snapshot, e := service.CreateTemplate(ctx, objectOperator, r.ID, "create-template-key", input)
	if e != nil {
		t.Fatal(e)
	}
	replay, e := service.CreateTemplate(ctx, objectOperator, r.ID, "create-template-key", input)
	if e != nil || !reflect.DeepEqual(snapshot, replay) {
		t.Fatal(replay, e)
	}
	input.Name = "different"
	if _, e = service.CreateTemplate(ctx, objectOperator, r.ID, "create-template-key", input); !errors.Is(e, objectentity.ErrCreationConflict) {
		t.Fatal(e)
	}
	page, e := service.ListTemplates(ctx, objectOperator, r.ID, "")
	if e != nil || len(page.Items) != 1 {
		t.Fatal(page, e)
	}
	read, e := service.GetTemplate(ctx, objectOperator, r.ID, snapshot.ID)
	if e != nil || !reflect.DeepEqual(read, snapshot) {
		t.Fatal(read, e)
	}
	const n = 5
	results := make([]objectdto.TemplateInstance, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			results[i], errs[i] = service.InstantiateTemplate(ctx, objectOperator, r.ID, snapshot.ID, "apply-template-key", "")
		})
	}
	wg.Wait()
	for i := range n {
		if errs[i] != nil || !reflect.DeepEqual(results[0], results[i]) {
			t.Fatalf("replay %d: %+v %v", i, results[i], errs[i])
		}
	}
	first := results[0]
	if len(first.ObjectIDs) != 3 || len(first.Nodes) != 3 || collectionCount(t, ctx, store.repositoryRef(r.ID), "objects") != 3 {
		t.Fatal(first)
	}
	for i, id := range first.ObjectIDs {
		obj, e := service.Get(ctx, objectOperator, r.ID, id)
		if e != nil {
			t.Fatal(e)
		}
		if obj.TemplateID != snapshot.ID || obj.TemplateVersion != 1 || obj.TemplateNodeID != snapshot.Nodes[i].ID {
			t.Fatal(obj)
		}
		if i == 0 && (obj.ParentID != first.ObjectIDs[2] || obj.CompletedQuantity != "0" || obj.Quantity != "2") {
			t.Fatal(obj)
		}
	}
	second, e := service.InstantiateTemplate(ctx, objectOperator, r.ID, snapshot.ID, "another-apply-key", first.RootObjectID)
	if e != nil || second.RootObjectID == first.RootObjectID {
		t.Fatal(second, e)
	}
	root, e := service.Get(ctx, objectOperator, r.ID, second.RootObjectID)
	if e != nil || root.ParentID != first.RootObjectID {
		t.Fatal(root, e)
	}
	_, e = service.InstantiateTemplate(ctx, objectOperator, r.ID, snapshot.ID, "apply-template-key", first.RootObjectID)
	if !errors.Is(e, objectentity.ErrCreationConflict) {
		t.Fatal(e)
	}
	before := collectionCount(t, ctx, store.repositoryRef(r.ID), "objects")
	_, e = service.InstantiateTemplate(ctx, objectOperator, r.ID, snapshot.ID, "missing-parent-key", strings.Repeat("f", 32))
	if !errors.Is(e, objectentity.ErrNotFound) {
		t.Fatal(e)
	}
	if collectionCount(t, ctx, store.repositoryRef(r.ID), "objects") != before {
		t.Fatal("partial tree")
	}
	repos.denied = true
	_, e = service.InstantiateTemplate(ctx, objectOperator, r.ID, snapshot.ID, "denied-apply-key", "")
	if !errors.Is(e, objectentity.ErrNotFound) {
		t.Fatal(e)
	}
	repos.denied = false
	// Ordinary updates preserve provenance and do not mutate the template or other instances.
	obj, e := service.Get(ctx, objectOperator, r.ID, first.ObjectIDs[0])
	if e != nil {
		t.Fatal(e)
	}
	content := obj.Content
	content.Name = "獨立修改"
	content.CompletedQuantity = "1"
	one := "1"
	updated, e := service.Update(ctx, objectOperator, r.ID, obj.ID, objectentity.Update{Content: content, CompletedQuantity: &one, ExpectedVersion: 1})
	if e != nil || updated.TemplateID != snapshot.ID || updated.TemplateNodeID != "leaf" {
		t.Fatal(updated, e)
	}
	unchanged, e := service.Get(ctx, objectOperator, r.ID, second.ObjectIDs[0])
	if e != nil || unchanged.CompletedQuantity != "0" {
		t.Fatal(unchanged, e)
	}
	final, e := service.GetTemplate(ctx, objectOperator, r.ID, snapshot.ID)
	if e != nil || !reflect.DeepEqual(final, snapshot) {
		t.Fatal(final, e)
	}
	lostResponse, e := service.InstantiateTemplate(ctx, objectOperator, r.ID, snapshot.ID, "apply-template-key", "")
	if e != nil || !reflect.DeepEqual(lostResponse, first) {
		t.Fatal(lostResponse, e)
	}
}

func TestEmulatorTemplateRollbackAfterBufferedWrites(t *testing.T) {
	ctx, store, r := emulatorStore(t)
	repos := &templateRepositories{r: r}
	service := objectapp.Service{Repositories: repos, Store: store, Templates: store}
	snapshot, e := service.CreateTemplate(ctx, objectOperator, r.ID, "rollback-create-key", objectdto.TemplateCreation{Name: "tree", Nodes: []template.Node{{ID: "root", Name: "root"}, {ID: "child", ParentID: "root", Name: "child"}}})
	if e != nil {
		t.Fatal(e)
	}
	plan := []objectentity.Content{{Name: "root"}, {Name: ""}}
	// The second node fails after the first tx.Create has buffered a write.
	_, e = store.InstantiateTemplate(ctx, r, objectOperator, "rollback-apply-key", snapshot, "", plan)
	if !errors.Is(e, objectentity.ErrInput) {
		t.Fatal(e)
	}
	for _, name := range []string{"objects", "objectTemplateInstanceReceipts"} {
		if collectionCount(t, ctx, store.repositoryRef(r.ID), name) != 0 {
			t.Fatalf("partial %s after aborted transaction", name)
		}
	}
	result, e := service.InstantiateTemplate(ctx, objectOperator, r.ID, snapshot.ID, "rollback-apply-key", "")
	if e != nil || len(result.ObjectIDs) != 2 {
		t.Fatal(result, e)
	}
}

func TestEmulatorEditedTemplate(t *testing.T) {
	ctx, store, r := emulatorStore(t)
	service := objectapp.Service{Repositories: &templateRepositories{r: r}, Store: store, Templates: store}
	source := []template.Node{
		{ID: "root", Name: "電力系統"},
		{ID: "cable", ParentID: "root", Name: "高壓線"},
		{ID: "branch", ParentID: "root", Name: "接地工程"},
		{ID: "leaf", ParentID: "branch", Name: "接地測試"},
	}
	snapshot, err := service.CreateTemplate(ctx, objectOperator, r.ID, "create-edited-template", objectdto.TemplateCreation{Name: "電力系統", Nodes: source})
	if err != nil {
		t.Fatal(err)
	}
	apply := func(nodes []template.Node) (objectdto.TemplateInstance, error) {
		return service.InstantiateTemplate(ctx, objectOperator, r.ID, snapshot.ID, "apply-edited-template", "", nodes)
	}
	if _, err := apply([]template.Node{source[0], source[3]}); !errors.Is(err, objectentity.ErrInput) {
		t.Fatalf("orphan should be rejected: %v", err)
	}
	if got := collectionCount(t, ctx, store.repositoryRef(r.ID), "objects"); got != 0 {
		t.Fatalf("invalid request wrote %d objects", got)
	}
	edits := append([]template.Node(nil), source[:2]...)
	edits[1].Name, edits[1].Quantity, edits[1].Unit = "高壓線敷設", "6400.0", "米"
	first, err := apply(edits)
	if err != nil || len(first.ObjectIDs) != 2 {
		t.Fatalf("apply: %+v %v", first, err)
	}
	got, err := service.Get(ctx, objectOperator, r.ID, first.ObjectIDs[1])
	if err != nil || got.Name != "高壓線敷設" || got.Quantity != "6400" || got.Unit != "米" || got.ParentID != first.RootObjectID {
		t.Fatalf("read back: %+v %v", got, err)
	}
	replay, err := apply(edits)
	if err != nil || !reflect.DeepEqual(first, replay) {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	edits[1].Quantity = "6500"
	if _, err := apply(edits); !errors.Is(err, objectentity.ErrCreationConflict) {
		t.Fatalf("changed request should conflict: %v", err)
	}
	if got := collectionCount(t, ctx, store.repositoryRef(r.ID), "objects"); got != 2 {
		t.Fatalf("want exactly two objects, got %d", got)
	}
	unchanged, err := service.GetTemplate(ctx, objectOperator, r.ID, snapshot.ID)
	if err != nil || !reflect.DeepEqual(snapshot, unchanged) {
		t.Fatalf("source template changed: %+v %v", unchanged, err)
	}
}

func TestEmulatorPersonalTemplateAcrossRepositories(t *testing.T) {
	ctx, store, r := emulatorStore(t)
	repos := &templateRepositories{r: r}
	service := objectapp.Service{Repositories: repos, Store: store, PersonalTemplates: store}
	nodes := []template.Node{{ID: "root", Name: "電力系統"}, {ID: "cable", ParentID: "root", Name: "線材", Unit: "米"}}
	created, err := service.CreatePersonalTemplate(ctx, templateAuthor, "create-personal-key", objectdto.TemplateCreation{Name: "電力", Nodes: nodes})
	if err != nil {
		t.Fatal(err)
	}
	for actor, want := range map[string]int{templateAuthor: 1, templateReader: 0} {
		page, err := service.ListPersonalTemplates(ctx, actor, "")
		if err != nil || len(page.Items) != want {
			t.Fatalf("list %s: %+v %v", actor, page, err)
		}
	}
	apply := func(actor string, target repositorydto.ContentScope, plan []template.Node) (objectdto.TemplateInstance, error) {
		repos.r = target
		return service.InstantiatePersonalTemplate(ctx, actor, target.ID, created.ID, "apply-personal-key", "", plan)
	}
	if _, err := apply(templateReader, r, nodes); !errors.Is(err, objectentity.ErrNotFound) {
		t.Fatalf("foreign source: %v", err)
	}
	repos.denied = true
	if _, err := apply(templateAuthor, r, nodes); !errors.Is(err, objectentity.ErrNotFound) {
		t.Fatalf("foreign target: %v", err)
	}
	repos.denied = false
	if got := collectionCount(t, ctx, store.repositoryRef(r.ID), "objects"); got != 0 {
		t.Fatalf("denied writes: %d", got)
	}
	first, err := apply(templateAuthor, r, nodes[:1])
	if err != nil || len(first.ObjectIDs) != 1 {
		t.Fatalf("apply first: %+v %v", first, err)
	}
	r2 := r
	r2.ID = strings.Repeat("b", 32)
	if _, err := store.repositoryRef(r2.ID).Set(ctx, map[string]any{"id": r2.ID, "ownerType": repositoryentity.OwnerOrganization, "ownerId": r2.OwnerID, "version": 1, "status": "ACTIVE"}); err != nil {
		t.Fatal(err)
	}
	root := store.Client.Collection("channels").Doc(store.ChannelID)
	grant, err := root.Collection("repositories").Doc(r.ID).Collection("collaborations").Documents(ctx).GetAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range grant {
		if _, err := store.repositoryRef(r2.ID).Collection("collaborations").Doc(doc.Ref.ID).Set(ctx, doc.Data()); err != nil {
			t.Fatal(err)
		}
	}
	nodes[1].Quantity = "6400"
	second, err := apply(templateAuthor, r2, nodes)
	if err != nil || len(second.ObjectIDs) != 2 || second.RootObjectID == first.RootObjectID {
		t.Fatalf("apply second: %+v %v", second, err)
	}
	got, err := service.Get(ctx, templateAuthor, r2.ID, second.ObjectIDs[1])
	if err != nil || got.Quantity != "6400" || got.Unit != "米" || got.ParentID != second.RootObjectID {
		t.Fatalf("read back: %+v %v", got, err)
	}
	replay, err := apply(templateAuthor, r2, nodes)
	if err != nil || !reflect.DeepEqual(second, replay) {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	nodes[1].Quantity = "6500"
	if _, err := apply(templateAuthor, r2, nodes); !errors.Is(err, objectentity.ErrCreationConflict) {
		t.Fatalf("changed replay: %v", err)
	}
	if got := collectionCount(t, ctx, store.repositoryRef(r2.ID), "objects"); got != 2 {
		t.Fatalf("expected two objects: %d", got)
	}
	source, err := store.GetPersonalTemplate(ctx, templateAuthor, created.ID)
	if err != nil || !reflect.DeepEqual(created.Nodes, source.Nodes) {
		t.Fatalf("source changed: %+v %v", source, err)
	}
}

func TestEmulatorPersonalTemplateRevision(t *testing.T) {
	ctx, store, r := emulatorStore(t)
	s := objectapp.Service{Repositories: &templateRepositories{r: r}, PersonalTemplates: store, Templates: store, Store: store}
	first := objectdto.TemplateCreation{Name: "first", Nodes: []template.Node{{ID: "root", Name: "root"}}}
	original, err := s.CreatePersonalTemplate(ctx, templateAuthor, "original-request", first)
	if err != nil {
		t.Fatal(err)
	}
	old, err := s.InstantiatePersonalTemplate(ctx, templateAuthor, r.ID, original.ID, "apply-original-key", "", original.Nodes)
	if err != nil {
		t.Fatal(err)
	}
	edit := first
	edit.TemplateID = original.ID
	edit.BaseVersion = 1
	edit.Name = "second"
	updated, err := s.CreatePersonalTemplate(ctx, templateAuthor, "revision-request", edit)
	if err != nil || updated.ID != original.ID || updated.Version != 2 {
		t.Fatalf("revision %+v %v", updated, err)
	}
	if _, err = s.CreatePersonalTemplate(ctx, templateAuthor, "stale-request-key", edit); !errors.Is(err, objectentity.ErrConflict) {
		t.Fatalf("stale edit: %v", err)
	}
	replay, err := s.CreatePersonalTemplate(ctx, templateAuthor, "original-request", first)
	if err != nil || !reflect.DeepEqual(replay, original) {
		t.Fatalf("original replay %+v %v", replay, err)
	}
	replay, err = s.CreatePersonalTemplate(ctx, templateAuthor, "revision-request", edit)
	if err != nil || !reflect.DeepEqual(replay, updated) {
		t.Fatalf("revision replay %+v %v", replay, err)
	}
	page, err := s.ListPersonalTemplates(ctx, templateAuthor, "")
	if err != nil || len(page.Items) != 1 || page.Items[0].Version != 2 {
		t.Fatalf("list %+v %v", page, err)
	}
	obj, err := s.Get(ctx, templateAuthor, r.ID, old.RootObjectID)
	if err != nil || obj.TemplateVersion != 1 {
		t.Fatalf("old object %+v %v", obj, err)
	}
	newer, err := s.InstantiatePersonalTemplate(ctx, templateAuthor, r.ID, original.ID, "apply-new-version", "", updated.Nodes, 2)
	if err != nil || newer.TemplateVersion != 2 {
		t.Fatalf("new instance %+v %v", newer, err)
	}
}

func TestEmulatorManualAndTemplateChildrenShareObjectRules(t *testing.T) {
	ctx, store, repo := emulatorStore(t)
	service := objectapp.Service{Repositories: &templateRepositories{r: repo}, Store: store, PersonalTemplates: store}
	parent, err := service.Create(ctx, templateReader, repo.ID, "create-parent-object", objectentity.Content{Name: "parent"})
	if err != nil {
		t.Fatal(err)
	}
	want := objectentity.Content{Name: "child", ParentID: parent.ID}
	manual, err := service.Create(ctx, templateAuthor, repo.ID, "manual-child-object", want)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := service.CreatePersonalTemplate(ctx, templateAuthor, "create-child-template", objectdto.TemplateCreation{
		Name: "child template", Nodes: []template.Node{{ID: "root", Name: want.Name}},
	})
	if err != nil {
		t.Fatal(err)
	}
	instance, err := service.InstantiatePersonalTemplate(ctx, templateAuthor, repo.ID, snapshot.ID, "apply-child-template", parent.ID, snapshot.Nodes, snapshot.Version)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := service.Get(ctx, templateAuthor, repo.ID, instance.RootObjectID)
	if err != nil {
		t.Fatal(err)
	}
	for _, obj := range []objectentity.Object{manual, applied} {
		if obj.Content != want || obj.Version != 1 || obj.Status != objectentity.StatusNotStarted || !obj.CanEdit(templateAuthor) || obj.CanEdit(templateReader) {
			t.Fatalf("unexpected new child %+v", obj)
		}
		edit := objectentity.Update{Content: objectentity.Content{Name: "edited", Quantity: "9007199254740993.123456", Unit: "m"}, ExpectedVersion: 1}
		if _, err := service.Update(ctx, templateReader, repo.ID, obj.ID, edit); !errors.Is(err, objectentity.ErrForbidden) {
			t.Fatalf("parent creator edit: %v", err)
		}
		saved, err := service.Update(ctx, templateAuthor, repo.ID, obj.ID, edit)
		if err != nil || saved.ParentID != parent.ID || saved.Quantity != edit.Quantity || saved.Version != 2 || saved.TemplateID != obj.TemplateID || saved.TemplateVersion != obj.TemplateVersion {
			t.Fatalf("changed child %+v, error %v", saved, err)
		}
	}
	if manual.TemplateID != "" || applied.TemplateID != snapshot.ID || applied.TemplateVersion != snapshot.Version || applied.TemplateNodeID != "root" {
		t.Fatalf("unexpected provenance: manual %+v, applied %+v", manual, applied)
	}
	persisted, err := service.Get(ctx, templateReader, repo.ID, parent.ID)
	if err != nil || persisted.Version != parent.Version || persisted.Content != parent.Content {
		t.Fatalf("parent changed: %+v, %v", persisted, err)
	}
}
