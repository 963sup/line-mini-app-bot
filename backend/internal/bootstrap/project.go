package bootstrap

import (
	"cloud.google.com/go/firestore"
	discussiondb "github.com/963sup/line-mini-app-bot/internal/business/discussion/adapter/firestore"
	issuedb "github.com/963sup/line-mini-app-bot/internal/business/issue/adapter/firestore"
	objectdb "github.com/963sup/line-mini-app-bot/internal/business/object/adapter/firestore"
	orgdb "github.com/963sup/line-mini-app-bot/internal/business/organization/adapter/firestore"
	projectdb "github.com/963sup/line-mini-app-bot/internal/business/project/adapter/firestore"
	source "github.com/963sup/line-mini-app-bot/internal/business/project/adapter/repository"
	projectApplication "github.com/963sup/line-mini-app-bot/internal/business/project/application"
	repositorydb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	repositoryApplication "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
)

func newProjects(client *firestore.Client, channel string, repositories *repositoryApplication.Service, repoStore *repositorydb.Store, organizations *orgdb.Store) *projectApplication.Service {
	if client == nil || channel == "" || organizations == nil || repoStore == nil {
		return nil
	}
	projects := &projectdb.Store{Client: client, ChannelID: channel, OrganizationVisible: organizations.VisibleTo, Sources: projectdb.SourceReaders{RepositoryAccess: repoStore.CanReadOwned, Issue: issuedb.ProjectReference, Discussion: discussiondb.ProjectReference, Object: objectdb.ProjectReference}}
	return &projectApplication.Service{AuthorizeOrganization: projects.AuthorizeOrganization, Sources: source.Sources{Repositories: repositories}, Store: projects}
}
