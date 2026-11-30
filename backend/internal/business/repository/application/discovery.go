package application

import (
	"context"

	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type DiscoveryStore interface {
	DiscoverableCandidates(context.Context, string) (repositorydto.Page, error)
}

type Discovery struct{ Store DiscoveryStore }

func (d Discovery) ListDiscoverable(ctx context.Context, actor, cursor string) (repositorydto.Page, error) {
	if actor == "" || d.Store == nil {
		return repositorydto.Page{}, repositoryentity.ErrUnavailable
	}
	page, err := d.Store.DiscoverableCandidates(ctx, cursor)
	if err != nil {
		return repositorydto.Page{}, err
	}
	items := page.Items[:0]
	for _, item := range page.Items {
		if item.Status == "ACTIVE" {
			items = append(items, item)
		}
	}
	page.Items = items
	return page, nil
}
