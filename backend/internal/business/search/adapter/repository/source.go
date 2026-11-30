package repository

import (
	"context"
	"errors"

	"github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	"github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/search/application/query"
)

type Source struct{ Discovery application.Discovery }

var _ query.RepositorySource = Source{}

func (s Source) ListDiscoverable(ctx context.Context, actor, cursor string) (query.Page, error) {
	page, err := s.Discovery.ListDiscoverable(ctx, actor, cursor)
	if errors.Is(err, entity.ErrCursor) {
		return query.Page{}, query.ErrInput
	}
	if err != nil {
		return query.Page{}, err
	}
	result := query.Page{NextCursor: page.NextCursor}
	for _, r := range page.Items {
		result.Items = append(result.Items, query.Item{ID: r.ID, DisplayName: r.Name})
	}
	return result, nil
}
