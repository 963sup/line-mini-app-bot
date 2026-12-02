package bootstrap

import (
	"cloud.google.com/go/firestore"
	enterprisecomposition "github.com/963sup/line-mini-app-bot/internal/business/enterprise/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
)

func newMembershipStore(db *firestore.Client, channel string) *membershipdb.Membership {
	return membershipdb.New(db, channel, membershipdb.ResourceReaders{
		OrganizationScope: orgcomposition.MembershipScope,
		OwnerRevision:     orgcomposition.OwnerRevision,
		EnterpriseScope:   enterprisecomposition.MembershipScope,
		TeamParent:        teamcomposition.MembershipParent,
	})
}
