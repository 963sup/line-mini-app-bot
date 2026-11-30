package port

import (
	"context"

	labeldto "github.com/963sup/line-mini-app-bot/internal/business/label/application/dto"
	labeldomain "github.com/963sup/line-mini-app-bot/internal/business/label/domain"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
)

type Repositories interface {
	ContentScope(context.Context, string, string) (repositorydto.ContentScope, error)
}

type Store interface {
	ListLabels(context.Context, repositorydto.ContentScope, string, string) (labeldto.Page, error)
	RenameLabel(context.Context, repositorydto.ContentScope, string, string, string, string) (labeldomain.Label, error)
	CreateLabel(context.Context, repositorydto.ContentScope, string, string, string) (labeldomain.Label, error)
}
