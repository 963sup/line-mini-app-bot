package firestore

import (
	"context"

	"cloud.google.com/go/firestore"
	repositorydto "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/application/dto"
	repositoryentity "github.com/963sup/line-mini-app-bot/internal/business/repository/internal/domain/entity"
)

// DiscoverableCandidates uses an opt-in filter so legacy documents remain hidden.
func (s *Store) DiscoverableCandidates(ctx context.Context, after string) (repositorydto.Page, error) {
	if !s.ready() {
		return repositorydto.Page{}, repositoryentity.ErrUnavailable
	}
	q := s.channel().Collection("repositories").Where("discoverable", "==", true).OrderBy(firestore.DocumentID, firestore.Asc)
	if after != "" {
		if !repositoryentity.ValidID(after) {
			return repositorydto.Page{}, repositoryentity.ErrCursor
		}
		q = q.StartAfter(after)
	}
	const size = 10
	docs, err := q.Limit(size + 1).Documents(ctx).GetAll()
	if err != nil {
		return repositorydto.Page{}, err
	}
	page := repositorydto.Page{}
	if len(docs) > size {
		page.NextCursor = docs[size-1].Ref.ID
		docs = docs[:size]
	}
	for _, doc := range docs {
		r, err := decode(doc, nil)
		if err != nil {
			return repositorydto.Page{}, err
		}
		page.Items = append(page.Items, r)
	}
	return page, nil
}
