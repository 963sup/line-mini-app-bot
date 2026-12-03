package repository

import (
	"context"
	"errors"

	repocontract "github.com/963sup/line-mini-app-bot/internal/business/repository"
	searchquery "github.com/963sup/line-mini-app-bot/internal/business/search"
)

type Source struct {
	Discover func(context.Context, string, string) (repocontract.DiscoveryPage, error)
}

var _ searchquery.RepositorySource = Source{}

func (s Source) ListPublicRepositories(ctx context.Context, actor, cursor string) (searchquery.Page, error) {
	page, err := s.Discover(ctx, actor, cursor)
	if errors.Is(err, repocontract.ErrCursor) {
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
