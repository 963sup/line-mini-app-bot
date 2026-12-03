package search

import (
	"context"
	"errors"
	"testing"
)

type sourceFunc func(context.Context, string, string) (Page, error)

func (f sourceFunc) ListPublicRepositories(ctx context.Context, actor, cursor string) (Page, error) {
	return f(ctx, actor, cursor)
}

func TestSearchFiltersOneVisiblePageAndScopesCursor(t *testing.T) {
	service := Service{Repositories: sourceFunc(func(_ context.Context, actor, cursor string) (Page, error) {
		if actor != "actor" || cursor != "position" {
			t.Fatalf("unexpected source scope: %q %q", actor, cursor)
		}
		return Page{
			Items:      []Item{{ID: "1", DisplayName: "Other"}, {ID: "2", DisplayName: "Alpha Repository"}},
			NextCursor: "next",
		}, nil
	})}

	first := Service{Repositories: sourceFunc(func(context.Context, string, string) (Page, error) {
		return Page{NextCursor: "position"}, nil
	})}
	page, err := first.Search(context.Background(), "actor", "repository", "alpha", "")
	if err != nil || page.NextCursor == "" {
		t.Fatalf("first page = %#v, %v", page, err)
	}
	page, err = service.Search(context.Background(), "actor", "repository", " ALPHA ", page.NextCursor)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != "2" || page.NextCursor == "" {
		t.Fatalf("filtered page = %#v, %v", page, err)
	}
	if _, err := service.Search(context.Background(), "other", "repository", "alpha", page.NextCursor); !errors.Is(err, ErrInput) {
		t.Fatalf("actor-mismatched cursor error = %v", err)
	}
}

func TestSearchRejectsInvalidInputAndUnavailableSource(t *testing.T) {
	service := Service{}
	for _, test := range []struct{ actor, kind, name string }{
		{"", "repository", "name"},
		{"actor", "organization", "name"},
		{"actor", "repository", "  "},
	} {
		if _, err := service.Search(context.Background(), test.actor, test.kind, test.name, ""); !errors.Is(err, ErrInput) {
			t.Fatalf("Search(%q, %q, %q) error = %v", test.actor, test.kind, test.name, err)
		}
	}
	if _, err := service.Search(context.Background(), "actor", "repository", "name", ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing source error = %v", err)
	}
}

type visibleSource func(context.Context, string, string, string) (Page, error)

func (f visibleSource) SearchVisible(ctx context.Context, actor, query, position string) (Page, error) {
	return f(ctx, actor, query, position)
}

func TestSearchCategoryPassesActorAndScopesCursor(t *testing.T) {
	source := visibleSource(func(_ context.Context, actor, query, position string) (Page, error) {
		if actor != "reader" || query != "alpha" || position != "" {
			t.Fatalf("unexpected source arguments: %q %q %q", actor, query, position)
		}
		return Page{Items: []Item{{ID: "1", DisplayName: "Display name"}}, NextCursor: "next"}, nil
	})
	service := Service{Sources: map[string]Source{"user": source, "topic": source}}
	ctx := context.Background()
	page, err := service.Search(ctx, "reader", "user", " ALPHA ", "")
	if err != nil || len(page.Items) != 1 || page.NextCursor == "" {
		t.Fatalf("page = %+v, err = %v", page, err)
	}
	if _, err := service.Search(ctx, "reader", "topic", "alpha", page.NextCursor); !errors.Is(err, ErrInput) {
		t.Fatalf("cross-category cursor error = %v", err)
	}
	if _, err := service.Search(ctx, "reader", "wiki", "alpha", ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unwired category error = %v", err)
	}
}
