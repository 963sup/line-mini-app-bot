package port

import (
	"context"

	milestonedto "github.com/963sup/line-mini-app-bot/internal/business/milestone/application/dto"
	milestonemodel "github.com/963sup/line-mini-app-bot/internal/business/milestone/domain"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/application/dto"
)

type Repositories interface {
	ContentScope(context.Context, string, string) (repositorydto.ContentScope, error)
}

type Store interface {
	ListMilestones(context.Context, repositorydto.ContentScope, string, string) (milestonedto.Page, error)
	GetMilestone(context.Context, repositorydto.ContentScope, string) (milestonemodel.Milestone, error)
	CreateMilestone(context.Context, repositorydto.ContentScope, string, string, milestonemodel.Content) (milestonemodel.Milestone, error)
	UpdateMilestone(context.Context, repositorydto.ContentScope, string, string, milestonemodel.Update) (milestonemodel.Milestone, error)
}
