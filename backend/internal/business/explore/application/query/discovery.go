package query

import (
	"context"
	"errors"
)

var (
	ErrInput       = errors.New("invalid discovery query")
	ErrUnavailable = errors.New("discovery source unavailable")
)

type Item struct {
	ID          string
	DisplayName string
}

type Recommendations struct {
	Repositories []Item
	Topics       []Item
}

type TrendingKind string

const (
	TrendingRepositories TrendingKind = "repository"
	TrendingDevelopers   TrendingKind = "developer"
)

type Period string

const (
	Today     Period = "today"
	ThisWeek  Period = "week"
	ThisMonth Period = "month"
)

// Sources apply current visibility before returning recommendations or rankings.
type RecommendationSource interface {
	RecommendVisible(ctx context.Context, actor string) (Recommendations, error)
}

type TrendingSource interface {
	RankVisible(ctx context.Context, actor string, kind TrendingKind, period Period) ([]Item, error)
}

type Service struct {
	Recommendations RecommendationSource
	Trending        TrendingSource
}

func (s Service) Recommend(ctx context.Context, actor string) (Recommendations, error) {
	if actor == "" {
		return Recommendations{}, ErrInput
	}
	if s.Recommendations == nil {
		return Recommendations{}, ErrUnavailable
	}
	return s.Recommendations.RecommendVisible(ctx, actor)
}

func (s Service) Rank(ctx context.Context, actor string, kind TrendingKind, period Period) ([]Item, error) {
	if actor == "" || (kind != TrendingRepositories && kind != TrendingDevelopers) {
		return nil, ErrInput
	}
	switch period {
	case Today, ThisWeek, ThisMonth:
	default:
		return nil, ErrInput
	}
	if s.Trending == nil {
		return nil, ErrUnavailable
	}
	return s.Trending.RankVisible(ctx, actor, kind, period)
}
