package port

import (
	"context"

	"github.com/963sup/line-mini-app-bot/internal/business/label"
	labeldto "github.com/963sup/line-mini-app-bot/internal/business/label/internal/application/dto"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

type Repositories interface {
	ContentScope(context.Context, string, string) (repository.ContentScope, error)
}

type Store interface {
	ListLabels(context.Context, repository.ContentScope, string, string) (labeldto.Page, error)
	RenameLabel(context.Context, repository.ContentScope, string, string, string, string) (label.Label, error)
	CreateLabel(context.Context, repository.ContentScope, string, string, string) (label.Label, error)
}
