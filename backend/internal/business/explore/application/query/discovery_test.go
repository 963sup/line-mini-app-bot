package query

import (
	"context"
	"errors"
	"testing"
)

type trendingSource func(context.Context, string, TrendingKind, Period) ([]Item, error)

func (f trendingSource) RankVisible(ctx context.Context, actor string, kind TrendingKind, period Period) ([]Item, error) {
	return f(ctx, actor, kind, period)
}

func TestRankValidatesScopeBeforeCallingSource(t *testing.T) {
	ctx := context.Background()
	service := Service{Trending: trendingSource(func(_ context.Context, actor string, kind TrendingKind, period Period) ([]Item, error) {
		if actor != "reader" || kind != TrendingDevelopers || period != ThisMonth {
			t.Fatalf("unexpected source scope: %q %q %q", actor, kind, period)
		}
		return []Item{{ID: "visible", DisplayName: "Visible developer"}}, nil
	})}
	if _, err := service.Rank(ctx, "", TrendingDevelopers, ThisMonth); !errors.Is(err, ErrInput) {
		t.Fatalf("anonymous rank error = %v", err)
	}
	if _, err := service.Rank(ctx, "reader", TrendingDevelopers, "year"); !errors.Is(err, ErrInput) {
		t.Fatalf("invalid period error = %v", err)
	}
	items, err := service.Rank(ctx, "reader", TrendingDevelopers, ThisMonth)
	if err != nil || len(items) != 1 || items[0].ID != "visible" {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
}

func TestRecommendRequiresActorAndSource(t *testing.T) {
	ctx := context.Background()
	service := Service{}
	if _, err := service.Recommend(ctx, ""); !errors.Is(err, ErrInput) {
		t.Fatalf("anonymous recommendations error = %v", err)
	}
	if _, err := service.Recommend(ctx, "reader"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unwired recommendations error = %v", err)
	}
}
