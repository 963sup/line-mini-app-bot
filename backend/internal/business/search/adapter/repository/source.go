package repository

import (
	"context"
	"errors"

	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
	searchquery "github.com/963sup/line-mini-app-bot/internal/business/search/application/query"
)

type Source struct{ Discovery repoapp.Discovery }

var _ searchquery.RepositorySource = Source{}

func (s Source) ListDiscoverable(ctx context.Context, actor, cursor string) (searchquery.Page, error) {
	page, err := s.Discovery.ListDiscoverable(ctx, actor, cursor)
	if errors.Is(err, repositoryentity.ErrCursor) {
		return searchquery.Page{}, searchquery.ErrInput
	}
	if err != nil {
		return searchquery.Page{}, err
	}
	result := searchquery.Page{NextCursor: page.NextCursor}
	for _, r := range page.Items {
		result.Items = append(result.Items, searchquery.Item{ID: r.ID, DisplayName: r.Name})
	}
	return result, nil
}
