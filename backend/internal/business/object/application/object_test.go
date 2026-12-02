package application

import (
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

import (
	"context"
	"errors"
	"strings"
	"testing"

	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
)

func content() objectentity.Content {
	return objectentity.Content{Name: "工項", Description: "完整說明", Type: "設備", Quantity: "11.000000", Unit: "SET", SourceDocument: "doc", SourceRevision: "v0", SourceItemNo: "10"}
}

func TestQuantityAndContent(t *testing.T) {
	minimal, err := objectentity.Normalize(objectentity.Content{Name: " 初步討論 "})
	if err != nil || minimal.Name != "初步討論" || minimal.Type != "" || minimal.Quantity != "" || minimal.Unit != "" || minimal.SpaceID != "" || minimal.CompletedQuantity != "" {
		t.Fatalf("name-only object: %+v %v", minimal, err)
	}

	c, e := objectentity.Normalize(content())
	if e != nil || c.Quantity != "11" {
		t.Fatalf("canonical: %+v %v", c, e)
	}
	for _, v := range []string{"0", "0.000000", "-1", "01", "1e3", "1.0000001", "1000000000000000000", "NaN"} {
		c := content()
		c.Quantity = v
		if _, e := objectentity.Normalize(c); !errors.Is(e, objectentity.ErrInput) {
			t.Errorf("accepted %q", v)
		}
	}
	for _, v := range []string{"0.000001", "999999999999999999.999999"} {
		c := content()
		c.Quantity = v
		if _, e := objectentity.Normalize(c); e != nil {
			t.Errorf("rejected %q: %v", v, e)
		}
	}
	c = content()
	c.Name = strings.Repeat("項", 121)
	if _, e := objectentity.Normalize(c); !errors.Is(e, objectentity.ErrInput) {
		t.Fatal("oversize accepted")
	}
}

func TestUpdateAuthorityVersionAndProvenance(t *testing.T) {
	c, _ := objectentity.Normalize(content())
	current := objectentity.Object{Content: c, CreatorID: "A", Status: "not_started", Version: 1}
	u := objectentity.Update{Content: c, Status: "completed", ExpectedVersion: 1}
	u.SourceDocument = ""
	u.SourceRevision = ""
	u.SourceItemNo = ""
	if _, e := objectentity.ApplyUpdate(current, "B", u); !errors.Is(e, objectentity.ErrForbidden) {
		t.Fatal(e)
	}
	u.ExpectedVersion = 2
	if _, e := objectentity.ApplyUpdate(current, "A", u); !errors.Is(e, objectentity.ErrConflict) {
		t.Fatal(e)
	}
	u.ExpectedVersion = 1
	next, e := objectentity.ApplyUpdate(current, "A", u)
	if e != nil || next.Status != "completed" || next.Version != 2 || next.SourceDocument != "doc" || next.SourceRevision != "v0" || next.SourceItemNo != "10" {
		t.Fatalf("source omission/status: %+v %v", next, e)
	}
	empty := ""
	u.Sources.SourceDocument = &empty
	next, e = objectentity.ApplyUpdate(current, "A", u)
	if e != nil || next.SourceDocument != "" || next.SourceRevision != "v0" {
		t.Fatalf("explicit clear: %+v %v", next, e)
	}
	u = objectentity.Update{Content: c, Status: current.Status, ExpectedVersion: 1}
	next, e = objectentity.ApplyUpdate(current, "A", u)
	if e != nil || next.Version != 1 {
		t.Fatal("noop", e)
	}
	u.Status = "approved"
	if _, e = objectentity.ApplyUpdate(current, "A", u); !errors.Is(e, objectentity.ErrInput) {
		t.Fatal(e)
	}
}

type repositories struct {
	r repositorydto.ContentScope
	e error
}

func (r repositories) ContentScope(context.Context, string, string) (repositorydto.ContentScope, error) {
	return r.r, r.e
}

type stubStore struct {
	calls int
	scope string
}

func (s *stubStore) List(_ context.Context, r repositorydto.ContentScope, _, _ string, _ ...string) (objectdto.Page, error) {
	s.calls++
	s.scope = r.ID
	return objectdto.Page{}, nil
}

func (s *stubStore) Get(_ context.Context, r repositorydto.ContentScope, _, _ string) (objectentity.Object, error) {
	s.calls++
	s.scope = r.ID
	return objectentity.Object{}, nil
}

func (s *stubStore) Create(_ context.Context, r repositorydto.ContentScope, _, _ string, _ objectentity.Content) (objectentity.Object, error) {
	s.calls++
	s.scope = r.ID
	return objectentity.Object{}, nil
}

func (s *stubStore) Update(_ context.Context, r repositorydto.ContentScope, _, _ string, _ objectentity.Update) (objectentity.Object, error) {
	s.calls++
	s.scope = r.ID
	return objectentity.Object{}, nil
}

func TestServiceScopesEveryOperation(t *testing.T) {
	id := strings.Repeat("a", 32)
	r := repositorydto.ContentScope{ID: id, OwnerID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}
	store := &stubStore{}
	s := Service{Repositories: repositories{r: r}, Store: store}
	ctx := context.Background()
	if _, e := s.Create(ctx, "A", id, strings.Repeat("k", 16), content()); e != nil {
		t.Fatal(e)
	}
	if store.scope != id || store.calls != 1 {
		t.Fatal(store)
	}
	for _, rr := range []repositories{{r: r, e: repositoryentity.ErrNotFound}, {r: repositorydto.ContentScope{ID: id, OwnerID: ""}}, {r: repositorydto.ContentScope{ID: strings.Repeat("b", 32), OwnerID: r.OwnerID}}} {
		s.Repositories = rr
		preparer := &captureDocument{}
		s.CandidatePreparer = preparer
		before := store.calls
		_, e1 := s.List(ctx, "A", id, "")
		_, e2 := s.Get(ctx, "A", id, id)
		_, e3 := s.Create(ctx, "A", id, strings.Repeat("k", 16), content())
		_, e4 := s.Update(ctx, "A", id, id, objectentity.Update{})
		_, e5 := s.ExtractCandidates(ctx, "A", id, objectdto.Document{Filename: "private.pdf"})
		if preparer.received.Filename != "" {
			t.Fatal("unauthorized document reached candidate preparation")
		}
		for _, e := range []error{e1, e2, e3, e4, e5} {
			if !errors.Is(e, objectentity.ErrNotFound) {
				t.Error(e)
			}
		}
		if store.calls != before {
			t.Fatal("unauthorized store call")
		}
	}
}

type captureDocument struct{ received objectdto.Document }

func (c *captureDocument) PrepareCandidates(_ context.Context, actor, repository string, d objectdto.Document) (objectdto.CandidateResult, error) {
	if actor != "A" || repository == "" {
		panic("lost authorized scope")
	}
	c.received = d
	return objectdto.CandidateResult{Candidates: []objectdto.Candidate{{Name: "工項"}}}, nil
}

func TestExtractCandidatesDelegatesWithoutWriting(t *testing.T) {
	id := strings.Repeat("a", 32)
	store := &stubStore{}
	s := Service{Repositories: repositories{r: repositorydto.ContentScope{ID: id, OwnerID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"}}, Store: store}
	doc := objectdto.Document{Filename: "清單.pdf", Data: []byte("document")}
	if _, err := s.ExtractCandidates(t.Context(), "A", id, doc); !errors.Is(err, objectentity.ErrUnavailable) {
		t.Fatal(err)
	}
	extractor := &captureDocument{}
	s.CandidatePreparer = extractor
	result, err := s.ExtractCandidates(t.Context(), "A", id, doc)
	if err != nil || len(result.Candidates) != 1 || extractor.received.Filename != doc.Filename || string(extractor.received.Data) != string(doc.Data) || store.calls != 0 {
		t.Fatalf("extraction=%v writes=%d error=%v", result, store.calls, err)
	}
}
