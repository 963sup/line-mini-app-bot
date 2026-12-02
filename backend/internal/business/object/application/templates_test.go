package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	objectcommand "github.com/963sup/line-mini-app-bot/internal/business/object/application/command"
	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/template"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type templateStoreStub struct {
	calls    int
	snapshot objectdto.Template
	plan     []objectentity.Content
}

func (s *templateStoreStub) CreateTemplate(_ context.Context, _ repositorydto.ContentScope, _, _ string, in objectdto.TemplateCreation) (objectdto.Template, error) {
	s.calls++
	return objectdto.Template{Name: in.Name, Nodes: in.Nodes}, nil
}

func (s *templateStoreStub) ListTemplates(context.Context, repositorydto.ContentScope, string, string) (objectdto.TemplatePage, error) {
	s.calls++
	return objectdto.TemplatePage{}, nil
}

func (s *templateStoreStub) GetTemplate(context.Context, repositorydto.ContentScope, string, string) (objectdto.Template, error) {
	s.calls++
	return s.snapshot, nil
}

func (s *templateStoreStub) InstantiateTemplate(_ context.Context, _ repositorydto.ContentScope, _, _ string, _ objectdto.Template, _ string, plan []objectentity.Content, _ ...[]template.Node) (objectdto.TemplateInstance, error) {
	s.calls++
	s.plan = plan
	return objectdto.TemplateInstance{}, nil
}

func TestTemplateValidationAndAuthority(t *testing.T) {
	rid := strings.Repeat("a", 32)
	base := objectdto.TemplateCreation{Name: " 範本 ", Nodes: []template.Node{{ID: "root", Name: " 根 "}, {ID: "child", ParentID: "root", Name: " 施工 ", Type: "work", Quantity: "2.000000", Unit: "組"}}}
	normalized, e := objectcommand.NormalizeTemplate(base)
	if e != nil || normalized.Name != "範本" || normalized.Nodes[1].Quantity != "2" {
		t.Fatal(normalized, e)
	}
	if base.Nodes[1].Name != " 施工 " {
		t.Fatal("mutated input")
	}
	cases := []objectdto.TemplateCreation{
		{Name: "", Nodes: base.Nodes},
		{Name: "x"},
		{Name: "x", Nodes: []template.Node{{ID: "r", Name: "x"}, {ID: "s", Name: "y"}}},
		{Name: "x", Nodes: []template.Node{{ID: "r", Name: "x"}, {ID: "s", ParentID: "s", Name: "y"}}},
		{Name: "x", Nodes: []template.Node{{ID: "r", Name: "x", Type: "work", Quantity: "2"}}},
		{Name: "x", Nodes: []template.Node{{ID: "r", Name: "x", Quantity: "-1"}}},
		{Name: "x", Nodes: []template.Node{{ID: "r", Name: "x"}, {ID: "s", ParentID: "missing", Name: "y"}}},
	}
	for _, in := range cases {
		if _, e := objectcommand.NormalizeTemplate(in); !errors.Is(e, objectentity.ErrInput) {
			t.Fatalf("accepted %+v: %v", in, e)
		}
	}
	tooLarge := objectdto.TemplateCreation{Name: "x"}
	for i := range 101 {
		tooLarge.Nodes = append(tooLarge.Nodes, template.Node{ID: strings.Repeat("a", i+1), Name: "x"})
	}
	if _, e := objectcommand.NormalizeTemplate(tooLarge); !errors.Is(e, objectentity.ErrInput) {
		t.Fatal(e)
	}
	store := &templateStoreStub{snapshot: objectdto.Template{ID: rid, RepositoryID: rid, Version: 1, Nodes: normalized.Nodes}}
	repo := repositorydto.ContentScope{ID: rid, OwnerID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}
	service := Service{Repositories: repositories{r: repo}, Store: &stubStore{}, Templates: store}
	if _, e := service.InstantiateTemplate(t.Context(), "actor", rid, rid, strings.Repeat("k", 16), ""); e != nil {
		t.Fatal(e)
	}
	if store.plan[1].CompletedQuantity != "0" || store.plan[1].Quantity != "2" {
		t.Fatal(store.plan)
	}
	service.Repositories = repositories{e: repositoryentity.ErrNotFound}
	before := store.calls
	_, e1 := service.CreateTemplate(t.Context(), "actor", rid, strings.Repeat("k", 16), base)
	_, e2 := service.ListTemplates(t.Context(), "actor", rid, "")
	_, e3 := service.GetTemplate(t.Context(), "actor", rid, rid)
	_, e4 := service.InstantiateTemplate(t.Context(), "actor", rid, rid, strings.Repeat("k", 16), "")
	for _, e := range []error{e1, e2, e3, e4} {
		if !errors.Is(e, objectentity.ErrNotFound) {
			t.Fatal(e)
		}
	}
	if store.calls != before {
		t.Fatal("unauthorized store call")
	}
}
