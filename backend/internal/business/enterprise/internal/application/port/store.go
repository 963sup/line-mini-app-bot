package port

import (
	"context"

	enterprisecontract "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/application/dto"
)

type Store interface {
	CreateEnterprise(context.Context, string, string) (*enterprisecontract.Link, error)
	Enterprise(context.Context, string, string) (*enterprisedto.Detail, error)
	RunOrganizationLink(ctx context.Context, id, organization string, apply func(OrganizationLink) (*enterprisecontract.Link, error)) (*enterprisecontract.Link, error)
}

type EnterpriseFacts struct {
	Name                 string
	Active, ActorIsOwner bool
}

type OrganizationLink interface {
	Enterprise(actor string) (EnterpriseFacts, error)
	AttachForOwner(actor string) error
}
