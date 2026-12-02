// Package summary defines data passed between collection, recovery, and delivery.
package summary

import "time"

type Message struct {
	ID, EventID, UserID, Text string
	OccurredAt, ExpireAt      time.Time
	Epoch                     int64
	Deleted                   bool
	EditedAt                  int64
}

// JobReference identifies the scheduled work and its stable delivery retry key.
type JobReference struct{ ID, GroupID, RetryKey string }
