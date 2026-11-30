package port

import (
	"context"

	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise/application/dto"
)

type Store interface {
	CreateEnterprise(context.Context, string, string) (*enterprisedto.Link, error)
	Enterprise(context.Context, string, string) (*enterprisedto.Detail, error)
	RunOrganizationLink(ctx context.Context, id, organization string, apply func(OrganizationLink) (*enterprisedto.Link, error)) (*enterprisedto.Link, error)
}

type EnterpriseFacts struct {
	Name                 string
	Active, ActorIsOwner bool
}

type OrganizationLink interface {
	Enterprise(actor string) (EnterpriseFacts, error)
	AttachForOwner(actor string) error
}
