package bootstrap

import (
	"cloud.google.com/go/firestore"
	journaldb "github.com/963sup/line-mini-app-bot/internal/business/journal/adapter/firestore"
	journalport "github.com/963sup/line-mini-app-bot/internal/business/journal/application/port"
	journalquery "github.com/963sup/line-mini-app-bot/internal/business/journal/application/query"
	objectdb "github.com/963sup/line-mini-app-bot/internal/business/object/adapter/firestore"
	projectdb "github.com/963sup/line-mini-app-bot/internal/business/project/adapter/firestore"
	projectapp "github.com/963sup/line-mini-app-bot/internal/business/project/application"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	spacestore "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore/space"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
)

type journalGroupCatalog interface {
	journalquery.GroupCatalog
	AllowsGroup(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
}

func newJournals(groups journalGroupCatalog, store *repodb.Store, repositories *repoapp.Service, projects *projectapp.Service, projectStore *projectdb.Store) journalport.Operations {
	if groups == nil || store == nil || repositories == nil || projects == nil || projectStore == nil {
		return nil
	}
	return &journaldb.Store{ObjectName: objectdb.ReferenceName, SpaceName: spacestore.ReferenceName, CheckProject: projectStore.CheckReference, AllowsGroup: groups.AllowsGroup, AllowsRepository: store.AllowsRepository, Client: store.Client, Channel: store.ChannelID, ReferenceCatalog: journalquery.ReferenceCatalog{Groups: groups, LookupVisibleRepositoryOwner: repositories.LookupVisibleOwner, LookupVisibleProjectOwnerID: projects.LookupVisibleOwnerID}}
}
