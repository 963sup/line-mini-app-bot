package query

import (
	"context"
	"errors"
	"testing"

	"github.com/963sup/line-mini-app-bot/internal/business/topic/domain"
)

type sourceFunc func(context.Context, string, domain.Slug) (Topic, error)

func (f sourceFunc) FindVisible(ctx context.Context, actor string, slug domain.Slug) (Topic, error) {
	return f(ctx, actor, slug)
}

func TestGetScopesLookupAndNormalizesSlug(t *testing.T) {
	calls := 0
	service := New(sourceFunc(func(_ context.Context, actor string, slug domain.Slug) (Topic, error) {
		calls++
		if actor != "reader" || slug.String() != "cloud-run" {
			t.Fatalf("unexpected lookup: %q %q", actor, slug)
		}
		return Topic{Slug: slug, Name: "Cloud Run"}, nil
	}))
	ctx := context.Background()
	if _, err := service.Get(ctx, "", "cloud-run"); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("unauthenticated error = %v", err)
	}
	if _, err := service.Get(ctx, "reader", "cloud/run"); !errors.Is(err, domain.ErrInvalidSlug) {
		t.Fatalf("invalid slug error = %v", err)
	}
	got, err := service.Get(ctx, "reader", " Cloud-Run ")
	if err != nil || got.Name != "Cloud Run" || calls != 1 {
		t.Fatalf("lookup = %#v, %v, calls=%d", got, err, calls)
	}
}
