package firestore

import (
	"errors"
	"strconv"

	"cloud.google.com/go/firestore"
	history "github.com/963sup/line-mini-app-bot/internal/business/change"
	"github.com/963sup/line-mini-app-bot/internal/business/issue"
	issuepolicy "github.com/963sup/line-mini-app-bot/internal/business/issue/internal/domain/policy"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Versions(tx *firestore.Transaction, parent *firestore.DocumentRef, id string, versions [2]int64) (out [2]history.Version, err error) {
	doc := parent.Collection("issues").Doc(id)
	snap, err := tx.Get(doc)
	current, err := decode(snap, err, parent.ID)
	if errors.Is(err, issue.ErrNotFound) {
		return out, history.ErrNotFound
	}
	if err != nil {
		return out, err
	}
	for i, v := range versions {
		if v > current.Version {
			return out, history.ErrNotFound
		}
		snap, err := tx.Get(doc.Collection("changes").Doc(strconv.FormatInt(v, 10)))
		if status.Code(err) == codes.NotFound {
			return out, history.ErrNotFound
		}
		if err != nil {
			return out, err
		}
		var c change
		if err := snap.DataTo(&c); err != nil {
			return out, err
		}
		if !validStoredAssignees(snap, "priorAssigneeIds", c.PriorAssigneeIDs) || !validStoredAssignees(snap, "assigneeIds", c.AssigneeIDs) || c.Version != v || c.At.IsZero() || c.ActorID == "" || !issuepolicy.ValidState(c.To) {
			return out, history.ErrNotFound
		}
		out[i] = history.Version{At: c.At, AuthorID: c.ActorID, Fields: map[string]string{"state": c.To, "closeReason": c.CloseReason}}
	}
	return out, nil
}
