package composition

import (
	"context"
	"net/http"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	"github.com/963sup/line-mini-app-bot/internal/business/change"
	changehttp "github.com/963sup/line-mini-app-bot/internal/business/change/internal/adapter/http"
	"github.com/963sup/line-mini-app-bot/internal/business/identity"
	"github.com/963sup/line-mini-app-bot/internal/business/repository"
	httpapi "github.com/963sup/line-mini-app-bot/internal/transport/http/api"
)

type Versions func(*firestore.Transaction, *firestore.DocumentRef, string, [2]int64) ([2]change.Version, error)
type Dependencies struct {
	DB          *firestore.Client
	Channel     string
	Scope       func(context.Context, string, string) (repository.ContentScope, error)
	Allows      func(*firestore.Transaction, string, string, string, auth.RepositoryPermission) (bool, error)
	Byline      func(*firestore.Transaction, string, string) (*identity.Attribution, error)
	Issue, Wiki Versions
}

func Register(mux *http.ServeMux, authenticator interface {
	Authenticate(http.ResponseWriter, *http.Request) (string, string, bool)
}, d Dependencies) {
	h := changehttp.Handler{Auth: authenticator}
	if d.DB != nil && d.Scope != nil && d.Allows != nil && d.Issue != nil && d.Wiki != nil {
		h.Read = d.compare
	}
	httpapi.RegisterChange(mux, h)
}
func (d Dependencies) compare(ctx context.Context, actor, kind, repo, id string, pair [2]int64) (result change.Diff, err error) {
	scope, err := d.Scope(ctx, actor, repo)
	if err != nil {
		return result, err
	}
	read := d.Issue
	if kind == "wiki" {
		read = d.Wiki
	}
	ref := d.DB.Collection("channels").Doc(d.Channel).Collection("repositories").Doc(repo)
	err = d.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		allowed, err := d.Allows(tx, repo, scope.OwnerID, actor, auth.ViewRepositoryCollaboration)
		if err != nil {
			return err
		}
		if !allowed {
			return change.ErrNotFound
		}
		versions, err := read(tx, ref, id, pair)
		if err != nil {
			return err
		}
		result = change.Compare(versions[0], versions[1])
		if d.Byline != nil {
			result.FromAuthor, err = d.Byline(tx, actor, versions[0].AuthorID)
			if err != nil {
				return err
			}
			result.ToAuthor, err = d.Byline(tx, actor, versions[1].AuthorID)
		}
		return err
	}, firestore.ReadOnly)
	return result, err
}
