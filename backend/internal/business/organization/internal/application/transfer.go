package application

import (
	"context"
	"github.com/963sup/line-mini-app-bot/internal/business/organization"
	"slices"

	"github.com/963sup/line-mini-app-bot/internal/business/identity"

	membershipdomain "github.com/963sup/line-mini-app-bot/internal/business/membership"
	organizationentity "github.com/963sup/line-mini-app-bot/internal/business/organization/internal/domain/entity"
)

// OwnershipWork exposes the facts and write that must share one transaction.
type OwnershipWork interface {
	Load() (organizationentity.Organization, []string, bool, error)
	SaveOwner(previous, successor string) error
}

type OwnershipStore interface {
	RunOwnershipTransfer(ctx context.Context, organizationID string, transfer func(OwnershipWork) (*organizationentity.Organization, error)) (*organizationentity.Organization, error)
}

func TransferOwnership(ctx context.Context, store OwnershipStore, actor, organizationID, target string) (*organizationentity.Organization, error) {
	return store.RunOwnershipTransfer(ctx, organizationID, func(work OwnershipWork) (*organizationentity.Organization, error) {
		org, members, active, err := work.Load()
		if err != nil {
			return nil, err
		}
		if org.OwnerUserID != actor || !active {
			return nil, organization.ErrNotFound
		}
		successor := ""
		for _, member := range members {
			if identity.ValidUserID(member) && membershipdomain.MemberRef(organizationID, member) == target {
				successor = member
				break
			}
		}
		result, err := org.TransferOwnership(actor, successor, slices.Contains(members, successor))
		if err != nil {
			return nil, err
		}
		if successor == actor {
			return &result, nil
		}
		return &result, work.SaveOwner(actor, successor)
	})
}
