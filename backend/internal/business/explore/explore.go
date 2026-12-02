// Package explore defines the search operation required by Explore.
package explore

import (
	"context"

	"github.com/963sup/line-mini-app-bot/internal/business/search"
)

type Searcher interface {
	Search(ctx context.Context, actor, kind, name, cursor string) (search.Page, error)
}
