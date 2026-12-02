package bootstrap

import (
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/journal"
	journalcomposition "github.com/963sup/line-mini-app-bot/internal/business/journal/composition"
	objectcomposition "github.com/963sup/line-mini-app-bot/internal/business/object/composition"
	projectcomposition "github.com/963sup/line-mini-app-bot/internal/business/project/composition"
)

type journalGroupCatalog interface {
	journal.GroupCatalog
	AllowsGroup(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
}

func newJournals(groups journalGroupCatalog, store *repositoryRuntime, projects *projectcomposition.Projects) journal.Operations {
	if groups == nil || store == nil || projects == nil {
		return nil
	}
	return journalcomposition.New(store.client, store.channel, journalcomposition.Sources{
		ObjectName: objectcomposition.ReferenceName, SpaceName: repocomposition.SpaceReferenceName, CheckProject: projects.CheckReference,
		AllowsGroup: groups.AllowsGroup, AllowsRepository: store.AllowsRepository, Groups: groups,
		LookupRepository: store.LookupVisibleReference, LookupVisibleProjectOwnerID: projects.LookupVisibleOwnerID,
	})
}
