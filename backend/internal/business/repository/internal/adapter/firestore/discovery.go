package firestore

import (
	"context"

	"cloud.google.com/go/firestore"
	auth "github.com/963sup/line-mini-app-bot/internal/business/authorization"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

// PublicRepositoryPage uses the visibility index to select candidates and reads
// their current documents through the overview policy before disclosure.
func (s *Store) PublicRepositoryPage(ctx context.Context, actor, after string) (repositorydto.Page, error) {
	if !s.ready() {
		return repositorydto.Page{}, repositoryentity.ErrUnavailable
	}
	q := s.channel().Collection("repositories").Where("visibility", "==", repositoryentity.Public).OrderBy(firestore.DocumentID, firestore.Asc)
	if after != "" {
		if !repositoryentity.ValidID(after) {
			return repositorydto.Page{}, repositoryentity.ErrCursor
		}
		q = q.StartAfter(after)
	}
	const size = 10
	page := repositorydto.Page{}
	err := s.Client.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		docs, err := tx.Documents(q.Limit(size + 1)).GetAll()
		if err != nil {
			return err
		}
		page = repositorydto.Page{}
		if len(docs) > size {
			page.NextCursor = docs[size-1].Ref.ID
			docs = docs[:size]
		}
		for _, doc := range docs {
			current, err := decode(doc, nil)
			if err != nil {
				return err
			}
			if current.Visibility != repositoryentity.Public {
				continue
			}
			item, err := s.authorizeVisible(tx, current, actor, auth.ViewRepositoryOverview, false)
			switch err {
			case nil:
				page.Items = append(page.Items, item)
			case repositoryentity.ErrNotFound:
				continue
			default:
				return err
			}
		}
		return nil
	}, firestore.ReadOnly)
	if err != nil {
		return repositorydto.Page{}, err
	}
	return page, nil
}
