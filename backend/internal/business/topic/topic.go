package topic

import (
	"context"
	"errors"
)

var (
	ErrUnauthenticated = errors.New("topic reader is unauthenticated")
	ErrUnavailable     = errors.New("topic source unavailable")
)

type Topic struct {
	Slug        Slug
	Name        string
	Description string
}

// Source returns the topic only when it is visible to the current actor.
type Source interface {
	FindVisible(ctx context.Context, actor string, slug Slug) (Topic, error)
}

type Service struct{ source Source }

func New(source Source) Service { return Service{source: source} }

func (s Service) Get(ctx context.Context, actor, name string) (Topic, error) {
	if actor == "" {
		return Topic{}, ErrUnauthenticated
	}
	slug, err := ParseSlug(name)
	if err != nil {
		return Topic{}, err
	}
	if s.source == nil {
		return Topic{}, ErrUnavailable
	}
	return s.source.FindVisible(ctx, actor, slug)
}
