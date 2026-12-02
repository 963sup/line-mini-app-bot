package bootstrap

import (
	"cloud.google.com/go/firestore"
	discussioncomposition "github.com/963sup/line-mini-app-bot/internal/business/discussion/composition"
	issuecomposition "github.com/963sup/line-mini-app-bot/internal/business/issue/composition"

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
		OrganizationVisible: organizations.VisibleTo, RepositoryAccess: repoStore.CanReadOwned,
		Issue: issuecomposition.ProjectReference, Discussion: discussioncomposition.ProjectReference,
		Object: func(tx *firestore.Transaction, root *firestore.DocumentRef, repositoryID, id string) (projectcontract.ObjectProgress, error) {
			value, err := objectcomposition.ProjectReference(tx, root, repositoryID, id)
			return projectcontract.ObjectProgress(value), err
		},
	}
	deps.LookupRepository = repoStore.LookupVisibleReference
	return projectcomposition.New(client, channel, deps)
}
