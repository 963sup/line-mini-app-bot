package firestore

import (
	"github.com/963sup/line-mini-app-bot/internal/business/summary/domain/entity/messagecollection"
	summaryentity "github.com/963sup/line-mini-app-bot/internal/business/summary/domain/entity/summarization"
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

func decodeMessage(snap *firestore.DocumentSnapshot, target *messagecollection.Message) error {
	var value messageDocument
	if err := snap.DataTo(&value); err != nil {
		return err
	}
	if value.ID == "" || snap.Ref.ID != firestorekey.Encode(value.ID) {
		return errors.New("summary message identity mismatch")
	}
	*target = messagecollection.Message(value)
	return nil
}

type jobDocument struct {
	ID, GroupID, Kind, Result, RetryKey, Status string
	Epoch, Revision                             int64
	Cutoff, ExpireAt, LeaseUntil                time.Time
	Lease                                       string
	// Sources contain identifiers only; no additional copy of chat content.
	Sources     []string
	SourceEdits []int64 // Positional versions of Sources; nil for legacy results.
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
	*target = summaryentity.Job(value)
	return nil
}
