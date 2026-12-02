package port

import (
	"context"

	objectdto "github.com/963sup/line-mini-app-bot/internal/business/object/application/dto"
	objectentity "github.com/963sup/line-mini-app-bot/internal/business/object/domain/entity"
	"github.com/963sup/line-mini-app-bot/internal/business/object/domain/template"

	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
)

// TemplateStore owns atomic snapshot creation and whole-tree commits with receipts.
// Implementations recheck the repository container and target parent before writing.
type TemplateStore interface {
	CreateTemplate(context.Context, repositorydto.ContentScope, string, string, objectdto.TemplateCreation) (objectdto.Template, error)
	ListTemplates(context.Context, repositorydto.ContentScope, string, string) (objectdto.TemplatePage, error)
	GetTemplate(context.Context, repositorydto.ContentScope, string, string) (objectdto.Template, error)
	InstantiateTemplate(context.Context, repositorydto.ContentScope, string, string, objectdto.Template, string, []objectentity.Content, ...[]template.Node) (objectdto.TemplateInstance, error)
}

// PersonalTemplateStore scopes snapshots to the authenticated actor.
type PersonalTemplateStore interface {
	CreatePersonalTemplate(context.Context, string, string, objectdto.TemplateCreation) (objectdto.Template, error)
	ListPersonalTemplates(context.Context, string, string) (objectdto.TemplatePage, error)
	InstantiatePersonalTemplate(context.Context, repositorydto.ContentScope, string, string, string, string, []template.Node, int64) (objectdto.TemplateInstance, error)
}
