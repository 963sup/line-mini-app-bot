package port

import (
	"context"

	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/dto"
)

type Store interface {
	CreateEnterprise(context.Context, string, string) (*dto.Link, error)
	Enterprise(context.Context, string, string) (*dto.Detail, error)
	RunOrganizationLink(ctx context.Context, id, organization string, apply func(OrganizationLink) (*dto.Link, error)) (*dto.Link, error)
}

type EnterpriseFacts struct {
	Name                 string
	Active, ActorIsOwner bool
}

type OrganizationLink interface {
	Enterprise(actor string) (EnterpriseFacts, error)
	AttachForOwner(actor string) error
}
