package port

import (
	"context"
	"github.com/963sup/line-mini-app-bot/internal/business/milestone"

	"github.com/963sup/line-mini-app-bot/internal/business/repository"
)

type Repositories interface {
	ContentScope(context.Context, string, string) (repository.ContentScope, error)
}

type Store interface {
	ListMilestones(context.Context, repository.ContentScope, string, string) (milestone.Page, error)
	GetMilestone(context.Context, repository.ContentScope, string, string) (milestone.Milestone, error)
	CreateMilestone(context.Context, repository.ContentScope, string, string, milestone.Content) (milestone.Milestone, error)
	UpdateMilestone(context.Context, repository.ContentScope, string, string, milestone.Update) (milestone.Milestone, error)
}
