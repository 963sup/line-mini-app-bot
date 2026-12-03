package command

import (
	"context"

	enterprise "github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/domain"

	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/application/port"
)

func OrganizationAffiliation(ctx context.Context, store port.Store, actor, id, organizationID string, change *enterprisedto.AffiliationChange) (*enterprisedto.OrganizationAffiliation, error) {
	return store.RunOrganizationLink(ctx, id, organizationID, func(work port.OrganizationLink) (*enterprisedto.OrganizationAffiliation, error) {
		ent, err := work.Enterprise(actor)
		if err != nil {
			return nil, err
		}
		if !ent.Active || !ent.ActorIsOwner {
			return nil, enterprise.ErrNotFound
		}
		return work.AffiliationForOwner(actor, change)
	})
}
