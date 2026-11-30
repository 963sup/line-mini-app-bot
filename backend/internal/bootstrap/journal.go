package bootstrap

import (
	journaldb "github.com/963sup/line-mini-app-bot/internal/business/journal/adapter/firestore"
	journalport "github.com/963sup/line-mini-app-bot/internal/business/journal/application/port"
	journalquery "github.com/963sup/line-mini-app-bot/internal/business/journal/application/query"
	objectdb "github.com/963sup/line-mini-app-bot/internal/business/object/adapter/firestore"
	projectapp "github.com/963sup/line-mini-app-bot/internal/business/project/application"
	repodb "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore"
	spacestore "github.com/963sup/line-mini-app-bot/internal/business/repository/adapter/firestore/space"
	repoapp "github.com/963sup/line-mini-app-bot/internal/business/repository/application"
)

func newJournals(groups journalquery.GroupCatalog, store *repodb.Store, repositories *repoapp.Service, projects *projectapp.Service) journalport.Operations {
	if groups == nil || store == nil || repositories == nil || projects == nil {
		return nil
	}
	return &journaldb.Store{ObjectName: objectdb.ReferenceName, SpaceName: spacestore.ReferenceName, RepositoryWritable: store.CanContribute, Client: store.Client, Channel: store.ChannelID, ReferenceCatalog: journalquery.ReferenceCatalog{Groups: groups, LookupVisibleRepositoryOwner: repositories.LookupVisibleOwner, LookupVisibleProjectOwnerID: projects.LookupVisibleOwnerID}}
}
