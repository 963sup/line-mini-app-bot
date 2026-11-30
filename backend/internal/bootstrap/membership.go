package bootstrap

import (
	"cloud.google.com/go/firestore"
	enterprisedb "github.com/963sup/line-mini-app-bot/internal/business/enterprise/adapter/firestore"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/firestore"
	membershipline "github.com/963sup/line-mini-app-bot/internal/business/membership/adapter/line"
	membershipapp "github.com/963sup/line-mini-app-bot/internal/business/membership/application"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/firestore"
	teamdb "github.com/963sup/line-mini-app-bot/internal/business/team/adapter/firestore"
)

func newMembershipStore(db *firestore.Client, channel string) membershipdb.Store {
	return membershipdb.Store{
		DB: db, Channel: channel,
		OrganizationScope: orgdb.MembershipScope,
		OwnerRevision:     orgdb.OwnerRevision,
		EnterpriseScope:   enterprisedb.MembershipScope,
		TeamParent:        teamdb.MembershipParent,
	}
}

func membershipInvitations(store membershipdb.Store, secret string) *membershipapp.Service {
	if store.DB == nil || store.Channel == "" || secret == "" {
		return nil
	}
	return &membershipapp.Service{
		Store: store,
		Code: func(actor, event string) string {
			return membershipline.InvitationCode(store.Channel, secret, actor, event)
		},
	}
}
