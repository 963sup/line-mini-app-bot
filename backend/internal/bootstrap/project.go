package bootstrap

import (
	"cloud.google.com/go/firestore"
	discussiondb "github.com/963sup/line-mini-app-bot/internal/business/discussion/adapter/firestore"
	issuedb "github.com/963sup/line-mini-app-bot/internal/business/issue/adapter/firestore"
	objectdb "github.com/963sup/line-mini-app-bot/internal/business/object/adapter/firestore"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/firestore"
	projectdb "github.com/963sup/line-mini-app-bot/internal/business/project/adapter/firestore"
	projectsource "github.com/963sup/line-mini-app-bot/internal/business/project/adapter/repository"
	projectapp "github.com/963sup/line-mini-app-bot/internal/business/project/application"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
)

func newProjects(client *firestore.Client, channel string, repositories *repoapp.Service, repoStore *repodb.Store, organizations *orgdb.Store) (*projectapp.Service, *projectdb.Store) {
	if client == nil || channel == "" || organizations == nil || repoStore == nil {
		return nil, nil
	}
	projects := &projectdb.Store{Client: client, ChannelID: channel, OrganizationVisible: organizations.VisibleTo, Sources: projectdb.SourceReaders{RepositoryAccess: repoStore.CanReadOwned, Issue: issuedb.ProjectReference, Discussion: discussiondb.ProjectReference, Object: objectdb.ProjectReference}}
	return &projectapp.Service{AuthorizeOrganization: projects.AuthorizeOrganization, Sources: projectsource.Sources{Repositories: repositories}, Store: projects}, projects
}
