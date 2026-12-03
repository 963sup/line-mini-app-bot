package firestore

import (
	summarycontract "github.com/963sup/line-mini-app-bot/internal/business/summary"
	summaryentity "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/domain/entity/summarization"
)

import (
	"errors"
	"github.com/963sup/line-mini-app-bot/internal/platform/firestore/key"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
)

type messageDocument struct {
	ID, EventID, UserID, Text string
	OccurredAt, ExpireAt      time.Time
	Epoch                     int64
	Deleted                   bool
	EditedAt                  int64
}

func decodeMessage(snap *firestore.DocumentSnapshot, target *summarycontract.Message) error {
	var value messageDocument
	if err := snap.DataTo(&value); err != nil {
		return err
	}
	if value.ID == "" || snap.Ref.ID != firestorekey.Encode(value.ID) {
		return errors.New("summary message identity mismatch")
	}
	*target = summarycontract.Message(value)
	return nil
}

type jobDocument struct {
	ID, GroupID, Kind, Result, RetryKey, Status string
	Epoch, Revision                             int64
	Cutoff, ExpireAt, LeaseUntil                time.Time
	Lease                                       string
	// Sources contain identifiers only; no additional copy of chat content.
	Sources     []string
	SourceEdits []int64 // Positional versions of the selected messages.
}

func decodeJob(snap *firestore.DocumentSnapshot, target *summaryentity.Job) error {
	var value jobDocument
	if err := snap.DataTo(&value); err != nil {
		return err
	}
	group := snap.Ref.Parent.Parent
	if group == nil || value.ID != snap.Ref.ID || value.GroupID == "" || strings.Contains(value.GroupID, "/") || group.ID != firestorekey.Encode(value.GroupID) {
		return errors.New("summary job identity mismatch")
	}
	if value.Result != "" {
		// Firestore decodes an empty array into a nil Go slice. Check the persisted
		// type so a valid empty summary remains distinct from a missing proof.
		raw, err := snap.DataAt("SourceEdits")
		if _, ok := raw.([]any); err != nil || !ok || len(value.Sources) != len(value.SourceEdits) {
			return errors.New("summary result missing source versions")
		}
		if value.SourceEdits == nil {
			value.SourceEdits = []int64{}
		}
	}
	*target = summaryentity.Job(value)
	return nil
}
