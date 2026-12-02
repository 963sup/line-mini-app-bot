package application

import (
	"context"

	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

type DiscoveryStore interface {
	DiscoverableCandidates(context.Context, string) (repositorydto.Page, error)
}

type Discovery struct{ Store DiscoveryStore }

func (d Discovery) ListDiscoverable(ctx context.Context, actor, cursor string) (repository.DiscoveryPage, error) {
	if actor == "" || d.Store == nil {
		return repository.DiscoveryPage{}, repositoryentity.ErrUnavailable
	}
	page, err := d.Store.DiscoverableCandidates(ctx, cursor)
	if err != nil {
		return repository.DiscoveryPage{}, err
	}
	result := repository.DiscoveryPage{NextCursor: page.NextCursor}
	for _, item := range page.Items {
		if item.Status == "ACTIVE" {
			result.Items = append(result.Items, repository.DiscoveryItem{ID: item.ID, Name: item.Name})
		}
	}
	return result, nil
}
