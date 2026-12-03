package firestore

import (
	"errors"
	"fmt"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/change"
	wikimodel "github.com/963sup/line-mini-app-bot/internal/business/wiki/internal/domain"
)

func Versions(tx *firestore.Transaction, parent *firestore.DocumentRef, id string, versions [2]int64) (out [2]change.Version, err error) {
	doc := parent.Collection("wikiPages").Doc(id)
	current, err := readWiki(tx.Get(doc))
	if errors.Is(err, wikimodel.ErrNotFound) {
		return out, change.ErrNotFound
	}
	if err != nil {
		return out, err
	}
	if current.ID != id || current.Version < versions[1] {
		return out, change.ErrNotFound
	}
	for i, v := range versions {
		p, err := readWiki(tx.Get(doc.Collection("revisions").Doc(fmt.Sprintf("%016d", v))))
		if errors.Is(err, wikimodel.ErrNotFound) {
			return out, change.ErrNotFound
		}
		if err != nil {
			return out, err
		}
		if p.ID != id || p.Version != v || p.UpdatedAt.IsZero() {
			return out, change.ErrNotFound
		}
		out[i] = change.Version{At: p.UpdatedAt, AuthorID: p.AuthorID, Fields: map[string]string{"title": p.Title, "body": p.Body}}
	}
	return out, nil
}
