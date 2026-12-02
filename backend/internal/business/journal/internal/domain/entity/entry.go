package entity

import (
	"errors"

	"github.com/963sup/line-mini-app-bot/internal/business/journal"
)

// ApplyReferenceCheck preserves the journaled work when a reader loses source access.
func ApplyReferenceCheck(w *journal.Work, err error, redactMissing bool) error {
	if !redactMissing || !errors.Is(err, journal.ErrNotFound) {
		return err
	}
	w.Reference = nil
	w.ObjectID = ""
	w.SpaceIDs = nil
	w.ObjectName = ""
	w.SpaceNames = nil
	return nil
}
