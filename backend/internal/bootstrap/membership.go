package bootstrap

import (
	"cloud.google.com/go/firestore"
	enterprisecomposition "github.com/963sup/line-mini-app-bot/internal/business/enterprise/composition"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"
)

func newMembershipStore(db *firestore.Client, channel string, account ...func(*firestore.Transaction, string) (bool, error)) *membershipdb.Membership {
	var activeAccount func(*firestore.Transaction, string) (bool, error)
	if len(account) != 0 {
		activeAccount = account[0]
	}
	qualification := membershipdb.New(db, channel, membershipdb.ResourceReaders{OrganizationScope: orgcomposition.MembershipScope})
	owners := orgcomposition.New(db, channel, orgcomposition.Dependencies{OrganizationMember: qualification.OrganizationMember, ActiveAccount: activeAccount})
	return membershipdb.New(db, channel, membershipdb.ResourceReaders{
		ResolveProfile: identitycomposition.VisibleProfileAccountLookup(db), ActiveAccount: identitycomposition.ActiveAccountLookup(db),
		OrganizationScope: orgcomposition.MembershipScope,
		EffectiveOwners:   owners.EffectiveOwners,
		RemoveOwner:       owners.RemoveDepartingOwner,
		EnterpriseScope:   enterprisecomposition.MembershipScope,
		TeamParent:        teamcomposition.MembershipParent,
	})
}
