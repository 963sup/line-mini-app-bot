package port

import (
	"context"

	enterprisecontract "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/application/dto"
)

type Store interface {
	CreateEnterprise(context.Context, string, string) (*enterprisecontract.Link, error)
	Enterprise(context.Context, string, string) (*enterprisedto.Detail, error)
	RunOrganizationLink(ctx context.Context, id, organization string, apply func(OrganizationLink) (*enterprisecontract.OrganizationAffiliation, error)) (*enterprisecontract.OrganizationAffiliation, error)
}

type EnterpriseFacts struct {
	Active, ActorIsOwner bool
}

type OrganizationLink interface {
	Enterprise(actor string) (EnterpriseFacts, error)
	AffiliationForOwner(actor string, change *enterprisecontract.AffiliationChange) (*enterprisecontract.OrganizationAffiliation, error)
}
