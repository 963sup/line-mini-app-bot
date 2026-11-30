package port

import (
	"context"

	milestonedto "github.com/963sup/line-mini-app-bot/internal/business/milestone/application/dto"
	milestonemodel "github.com/963sup/line-mini-app-bot/internal/business/milestone/domain"
	repositoryDomainEntity "github.com/963sup/line-mini-app-bot/internal/business/repository/domain/entity"
)

type Repositories interface {
	Get(context.Context, string, string) (repositoryDomainEntity.Repository, error)
}

type Store interface {
	ListMilestones(context.Context, repositoryDomainEntity.Repository, string, string) (milestonedto.Page, error)
	GetMilestone(context.Context, repositoryDomainEntity.Repository, string) (milestonemodel.Milestone, error)
	CreateMilestone(context.Context, repositoryDomainEntity.Repository, string, string, milestonemodel.Content) (milestonemodel.Milestone, error)
	UpdateMilestone(context.Context, repositoryDomainEntity.Repository, string, string, milestonemodel.Update) (milestonemodel.Milestone, error)
}
