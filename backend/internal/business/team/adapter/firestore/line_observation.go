package teamdb

import (
	"context"
	"time"

	"cloud.google.com/go/firestore"
	groupport "github.com/963sup/line-mini-app-bot/internal/business/team/application/port"
	groupentity "github.com/963sup/line-mini-app-bot/internal/business/team/domain/entity"
	groupevent "github.com/963sup/line-mini-app-bot/internal/business/team/domain/event"
	"github.com/963sup/line-mini-app-bot/internal/platform/line/lineid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// LINEObservation keeps the LINE event ordering on the Team document.
type LINEObservation struct {
	Store
}

func (s LINEObservation) ref(id string) *firestore.DocumentRef {
	return s.DB.Collection("channels").Doc(s.Channel).Collection("teams").Doc(id)
}

func (s LINEObservation) GetByID(ctx context.Context, id string) (groupentity.Group, error) {
	snap, err := s.ref(id).Get(ctx)
	if status.Code(err) == codes.NotFound {
		return groupentity.Group{}, groupentity.ErrNotFound
	}
	if err != nil {
		return groupentity.Group{}, err
	}
	var team struct {
		Name         string `firestore:"name"`
		Disconnected *bool  `firestore:"lineDisconnected"`
	}
	if err := snap.DataTo(&team); err != nil {
		return groupentity.Group{}, err
	}
	connection := ""
	if team.Disconnected != nil {
		connection = "ACTIVE"
		if *team.Disconnected {
			connection = "INACTIVE"
		}
	}
	return groupentity.Group{ID: id, GroupID: id, Name: team.Name, Status: connection}, nil
}

func (s LINEObservation) Observe(ctx context.Context, event groupevent.Observation) error {
	if !lineid.ValidGroup(event.GroupID) || event.EventID == "" || event.At.IsZero() ||
		(event.Status != "ACTIVE" && event.Status != "INACTIVE") {
		return groupport.ErrUnavailable
	}
	// Firestore timestamps retain microseconds. Compare at the stored precision on replay.
	event.At = event.At.Truncate(time.Microsecond)
	ref := s.ref(event.GroupID)
	return s.DB.RunTransaction(ctx, func(_ context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(ref)
		if err == nil {
			var previous struct {
				At           time.Time `firestore:"lineEventAt"`
				ID           string    `firestore:"lineEventId"`
				Disconnected *bool     `firestore:"lineDisconnected"`
			}
			if err := snap.DataTo(&previous); err != nil {
				return err
			}
			if previous.At.IsZero() != (previous.ID == "") {
				return groupport.ErrUnavailable
			}
			if previous.At.IsZero() {
				// Old projections have no LINE event watermark. Their last
				// server write is a conservative cutoff for delayed events.
				if !event.At.After(snap.UpdateTime) {
					return nil
				}
			}
			// At equal timestamps a leave wins. A pre-split watermark without
			// connection state also requires a newer event to establish a join.
			departed := previous.Disconnected != nil && *previous.Disconnected
			unknownJoin := previous.Disconnected == nil && event.Status == "ACTIVE"
			if event.At.Before(previous.At) || event.At.Equal(previous.At) && (event.EventID == previous.ID || departed || unknownJoin) {
				return nil
			}
		} else if status.Code(err) != codes.NotFound {
			return err
		}
		fields := map[string]any{"lineEventAt": event.At, "lineEventId": event.EventID, "lineDisconnected": event.Status == "INACTIVE"}
		if event.Name != "" {
			fields["name"] = event.Name
		}
		return tx.Set(ref, fields, firestore.MergeAll)
	})
}
