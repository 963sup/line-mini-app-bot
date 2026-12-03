package bootstrap

import (
	"cloud.google.com/go/firestore"
	discussioncomposition "github.com/963sup/line-mini-app-bot/internal/business/discussion/composition"
	enterprisecomposition "github.com/963sup/line-mini-app-bot/internal/business/enterprise/composition"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	issuecomposition "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"

	objectcomposition "github.com/963sup/line-mini-app-bot/internal/business/object/composition"
	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
	projectcontract "github.com/963sup/line-mini-app-bot/internal/business/project"
	projectcomposition "github.com/963sup/line-mini-app-bot/internal/business/project/composition"
)

func newProjects(client *firestore.Client, channel string, repoStore *repositoryRuntime, organizations *orgcomposition.Organization) *projectcomposition.Projects {
	if client == nil || channel == "" || organizations == nil || repoStore == nil {
		return nil
	}
	deps := projectcomposition.Dependencies{
		Access:              projectAccess(client, channel, organizations),
		OrganizationVisible: organizations.VisibleTo, ReadReference: repoStore.CanReadReference, RepositoryAccess: repoStore.CanReadOwned,
		Issue: issuecomposition.ProjectReference, Discussion: discussioncomposition.ProjectReference,
		Object: func(tx *firestore.Transaction, root *firestore.DocumentRef, repositoryID, id string) (projectcontract.ObjectProgress, error) {
			value, err := objectcomposition.ProjectReference(tx, root, repositoryID, id)
			return projectcontract.ObjectProgress(value), err
		},
	}
	deps.LookupRepository = repoStore.LookupVisibleReference
	return projectcomposition.New(client, channel, deps)
}

func projectAccess(client *firestore.Client, channel string, organizations *orgcomposition.Organization) projectcomposition.AccessReaders {
	members := newMembershipStore(client, channel)
	return projectcomposition.AccessReaders{
		ActiveAccount: identitycomposition.ActiveAccountLookup(client), OrganizationOwners: organizations.FormalOwners,
		MemberGeneration: members.OrganizationMemberGeneration, ActorTeams: func(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID, actor string) ([]string, error) {
			candidates, err := membershipdb.ParentIDs(tx, root, "team", actor)
			if err != nil {
				return nil, err
			}
			return teamcomposition.RepositoryTeams(tx, root, organizationID, candidates, func(teamID string) (bool, error) {
				return members.TeamMember(tx, root, teamID, "organization", organizationID, actor)
			})
		},
		CanPublish: func(tx *firestore.Transaction, root *firestore.DocumentRef, org string) (bool, error) {
			o, err := orgcomposition.ResourceScope(tx, root, org)
			if err != nil || o.Disabled {
				return false, err
			}
			if o.EnterpriseID == "" {
				return true, nil
			}
			e, err := enterprisecomposition.ResourceScope(tx, root, o.EnterpriseID)
			return !e.Disabled && !e.PrivateProjectsOnly, err
		},
		OrganizationTeam: func(tx *firestore.Transaction, root *firestore.DocumentRef, org, team string) (bool, error) {
			kind, owner, active, err := teamcomposition.MembershipParent(tx, root, team)
			return active && kind == "organization" && owner == org, err
		},
	}
}
