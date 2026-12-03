package bootstrap

import (
	repocomposition "github.com/963sup/line-mini-app-bot/internal/business/repository/composition"

	"github.com/963sup/line-mini-app-bot/internal/business/journal"
	journalcomposition "github.com/963sup/line-mini-app-bot/internal/business/journal/composition"
	objectcomposition "github.com/963sup/line-mini-app-bot/internal/business/object/composition"
	projectcomposition "github.com/963sup/line-mini-app-bot/internal/business/project/composition"
)

func newJournals(store *repositoryRuntime, projects *projectcomposition.Projects) journal.Operations {
	if store == nil || projects == nil {
		return nil
	}
	return journalcomposition.New(store.client, store.channel, journalcomposition.Sources{
		ObjectName: objectcomposition.ReferenceName, SpaceName: repocomposition.SpaceReferenceName, CheckProject: projects.CheckReference,
		AllowsRepository: store.AllowsRepository,
		LookupRepository: store.LookupVisibleReference, LookupVisibleProjectOwnerID: projects.LookupVisibleOwnerID,
	})
}
