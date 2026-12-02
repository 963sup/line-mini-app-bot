// Package composition assembles Journal with the owners of its reference sources.
package composition

import (
	"context"
	"net/http"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/journal"
	journaldb "github.com/963sup/line-mini-app-bot/internal/business/journal/internal/adapter/firestore"
	journalhttp "github.com/963sup/line-mini-app-bot/internal/business/journal/internal/adapter/http"
	journalquery "github.com/963sup/line-mini-app-bot/internal/business/journal/internal/application/query"
)

type Sources struct {
	Groups                      journal.GroupCatalog
	CheckProject                func(*firestore.Transaction, string, string, string, string) error
	AllowsGroup                 func(*firestore.Transaction, *firestore.DocumentRef, string, string) (bool, error)
	AllowsRepository            func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	ObjectName, SpaceName       func(*firestore.Transaction, *firestore.DocumentRef, string, string) (string, error)
	LookupRepository            func(ctx context.Context, actor, id string) (referenceID, ownerType, ownerID string, found bool, err error)
	LookupVisibleProjectOwnerID func(ctx context.Context, actor, ownerType, ownerID, id string) (string, error)
}

func New(client *firestore.Client, channel string, s Sources) journal.Operations {
	return &journaldb.Store{Client: client, Channel: channel, CheckProject: s.CheckProject, AllowsGroup: s.AllowsGroup,
		AllowsRepository: s.AllowsRepository, ObjectName: s.ObjectName, SpaceName: s.SpaceName,
		ReferenceCatalog: journalquery.ReferenceCatalog{Groups: s.Groups, LookupRepository: s.LookupRepository, LookupVisibleProjectOwnerID: s.LookupVisibleProjectOwnerID}}
}

func Register(mux *http.ServeMux, service journal.Operations, auth interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}) {
	journalhttp.Register(mux, service, auth)
}
