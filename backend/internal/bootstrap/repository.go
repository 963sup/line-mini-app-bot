package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"os"

	changecomposition "github.com/963sup/line-mini-app-bot/internal/business/change/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/discussion"
	discussioncomposition "github.com/963sup/line-mini-app-bot/internal/business/discussion/composition"
	identitycomposition "github.com/963sup/line-mini-app-bot/internal/business/identity/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	issuecomposition "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"
	membershipdb "github.com/963sup/line-mini-app-bot/internal/business/membership/composition"
	objectcomposition "github.com/963sup/line-mini-app-bot/internal/business/object/composition"
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"
	teamcomposition "github.com/963sup/line-mini-app-bot/internal/business/team/composition"

	projectcomposition "github.com/963sup/line-mini-app-bot/internal/business/project/composition"

	authorizationdb "github.com/963sup/line-mini-app-bot/internal/business/authorization/composition"
	labelcomposition "github.com/963sup/line-mini-app-bot/internal/business/label/composition"
	milestonecomposition "github.com/963sup/line-mini-app-bot/internal/business/milestone/composition"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	wikicomposition "github.com/963sup/line-mini-app-bot/internal/business/wiki/composition"

	"cloud.google.com/go/firestore"

	orgcomposition "github.com/963sup/line-mini-app-bot/internal/business/organization/composition"
)

func newIssues(labels *labelcomposition.Labels, milestones *milestonecomposition.Milestones, store *repositoryRuntime) issue.Operations {
	if store == nil {
		return nil
	}
	return newIssuesForScope(labels, milestones, store, store.ContentScope)
}

func newIssuesForScope(labels *labelcomposition.Labels, milestones *milestonecomposition.Milestones, store *repositoryRuntime, scope func(context.Context, string, string) (repository.ContentScope, error)) issue.Operations {
	return issuecomposition.New(store.client, store.channel, issuecomposition.Dependencies{
		Byline:       identitycomposition.BylineLookup(store.client),
		ResolveScope: scope, AllowsRepository: store.AllowsRepository, Numbering: store, Labels: labels, Milestones: milestones, OrganizationMember: membershipdb.OrganizationQualification(orgcomposition.MembershipScope),
	})
}

func newDiscussions(labels *labelcomposition.Labels, store *repositoryRuntime) discussion.Operations {
	if store == nil {
		return nil
	}
	return newDiscussionsForScope(labels, store, store.ContentScope)
}

func newDiscussionsForScope(labels *labelcomposition.Labels, store *repositoryRuntime, scope func(context.Context, string, string) (repository.ContentScope, error)) discussion.Operations {
	return discussioncomposition.New(store.client, store.channel, discussioncomposition.Dependencies{
		Byline:       identitycomposition.BylineLookup(store.client),
		ResolveScope: scope, AllowsRepository: store.AllowsRepository, Numbering: store, Labels: labels,
	})
}

type repositoryRuntime struct {
	*repocomposition.Repositories
	client  *firestore.Client
	channel string
}

func newRepositoryRuntime(client *firestore.Client, channel string, deps repocomposition.Dependencies) *repositoryRuntime {
	return &repositoryRuntime{Repositories: repocomposition.New(client, channel, deps), client: client, channel: channel}
}

func repositoryDependencies(client *firestore.Client, channel string, owners *orgcomposition.Organization) repocomposition.Dependencies {
	access := projectAccess(client, channel, owners)
	countProjects := projectcomposition.RepositoryProjectCounter(client, channel, access)
	members := newMembershipStore(client, channel)
	return repocomposition.Dependencies{
		Byline:         identitycomposition.BylineLookup(client),
		ConsumeBinding: authorizationdb.ConsumeBinding, FormalOwners: owners.FormalOwners, EffectiveOwners: owners.EffectiveOwners,
		ActiveAccount:           identitycomposition.ActiveAccountLookup(client),
		RepositoryOrganizations: owners.RepositoryOrganizations, OrganizationVisible: owners.VisibleTo,
		BaseRepositoryRole: owners.BaseRepositoryRole,
		OrganizationDelegations: repocomposition.DelegationReaders{
			BaseGrant: owners.BaseRepositoryGrant, MemberGeneration: members.OrganizationMemberGeneration,
			ParentIDs: membershipdb.ParentIDs, TeamGeneration: members.TeamGeneration, TeamPath: teamcomposition.RepositoryDelegationPath,
		}.OrganizationDelegations,
		EnterpriseAudienceRevision: owners.EnterpriseAudienceRevision,
		RepositoryTeamScope:        teamcomposition.RepositoryTeamScope,
		TeamCandidates:             teamcomposition.RepositoryTeamCandidates,
		RepositoryTeams:            access.ActorTeams,
		OrganizationTeamRole: func(tx *firestore.Transaction, root *firestore.DocumentRef, organizationID, teamID, actor string) (bool, string, error) {
			kind, owner, active, err := teamcomposition.MembershipParent(tx, root, teamID)
			if err != nil || !active || kind != "organization" || owner != organizationID {
				return false, "", err
			}
			role, err := members.TeamRole(tx, root, teamID, kind, owner, actor)
			return true, role, err
		},
		CheckResourceLocation: func(tx *firestore.Transaction, root *firestore.DocumentRef, ref repository.NumberedResource) error {
			if ref.ResourceType == "issue" {
				_, _, err := issuecomposition.ProjectReference(tx, root, ref.RepositoryID, ref.ResourceID)
				return err
			}
			_, err := discussioncomposition.ProjectReference(tx, root, ref.RepositoryID, ref.ResourceID)
			return err
		},
		CountIssues: issuecomposition.RepositoryIssueCounts, CountDiscussions: discussioncomposition.CountRepositoryDiscussions,
		CountMilestones: milestonecomposition.CountRepositoryMilestones, CountProjects: countProjects,
	}
}

func newRepositories(firestoreConfigured bool, getFirestore func() (*firestore.Client, error), channel string, owners *orgcomposition.Organization, verifyGroupMember func(context.Context, string, string) (bool, error)) (*repositoryRuntime, error) {
	if !firestoreConfigured || channel == "" || owners == nil {
		return nil, nil
	}
	client, err := getFirestore()
	if err != nil {
		return nil, fmt.Errorf("cannot initialize repository database")
	}
	deps := repositoryDependencies(client, channel, owners)
	deps.VerifyGroupMember = verifyGroupMember
	return newRepositoryRuntime(client, channel, deps), nil
}

func newObjects(store *repositoryRuntime) *objectcomposition.Objects {
	if store == nil {
		return nil
	}
	return newObjectsForScope(store, store.ProtectedScope)
}

func newObjectsForScope(store *repositoryRuntime, scope func(context.Context, string, string) (repository.ContentScope, error)) *objectcomposition.Objects {
	return objectcomposition.New(store.client, store.channel, objectcomposition.Dependencies{
		ResolveScope: scope, AllowsRepository: store.AllowsRepository, CheckSpaceAssignment: repocomposition.CheckSpaceAssignment,
		QueueQuantityEvents: os.Getenv("OBJECT_QUANTITY_PUBSUB_TOPIC") != "",
		DocumentAPIKey:      os.Getenv("OPENAI_API_KEY"), DocumentModel: os.Getenv("AI_DOCUMENT_MODEL"),
	})
}

func registerWiki(mux *http.ServeMux, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}, store *repositoryRuntime,
) {
	if store == nil {
		wikicomposition.Register(mux, auth, nil, "", wikicomposition.Dependencies{})
		return
	}
	wikicomposition.Register(mux, auth, store.client, store.channel, wikicomposition.Dependencies{
		Byline:       identitycomposition.BylineLookup(store.client),
		Repositories: store.Repositories, AllowsRepository: store.AllowsRepository,
	})
}

func newRepositoryContentStores(store *repositoryRuntime) (*labelcomposition.Labels, *milestonecomposition.Milestones) {
	if store == nil {
		return nil, nil
	}
	return labelcomposition.New(store.client, store.channel, labelcomposition.Dependencies{ResolveScope: store.ContentScope, AllowsRepository: store.AllowsRepository}),
		newRepositoryMilestones(store, store.ContentScope)
}

func newRepositoryMilestones(store *repositoryRuntime, scope func(context.Context, string, string) (repository.ContentScope, error)) *milestonecomposition.Milestones {
	return milestonecomposition.New(store.client, store.channel, milestonecomposition.Dependencies{
		Byline:       identitycomposition.BylineLookup(store.client),
		ResolveScope: scope, AllowsRepository: store.AllowsRepository, CountIssues: issuecomposition.MilestoneIssueCounts,
	})
}

func registerChanges(mux *http.ServeMux, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}, store *repositoryRuntime,
) {
	var d changecomposition.Dependencies
	if store != nil {
		d = changecomposition.Dependencies{DB: store.client, Channel: store.channel, Scope: store.ContentScope, Allows: store.AllowsRepository, Byline: identitycomposition.BylineLookup(store.client), Issue: issuecomposition.Versions, Wiki: wikicomposition.Versions}
	}
	changecomposition.Register(mux, auth, d)
}
