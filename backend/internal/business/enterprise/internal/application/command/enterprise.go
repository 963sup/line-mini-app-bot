package command

import (
	"context"

	enterprise "github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/domain"

	enterprisedto "github.com/963sup/line-mini-app-bot/internal/business/enterprise"
	"github.com/963sup/line-mini-app-bot/internal/business/enterprise/internal/application/port"
)

func AttachOrganization(ctx context.Context, store port.Store, actor, id, organizationID string) (*enterprisedto.Link, error) {
	return store.RunOrganizationLink(ctx, id, organizationID, func(work port.OrganizationLink) (*enterprisedto.Link, error) {
		ent, err := work.Enterprise(actor)
		if err != nil {
			return nil, err
		}
		if !ent.Active || !ent.ActorIsOwner {
			return nil, enterprise.ErrNotFound
		}
		if err := work.AttachForOwner(actor); err != nil {
			return nil, err
		}
		return &enterprisedto.Link{ID: id, Name: ent.Name}, nil
	})
}
