package summarization

import (
	"github.com/963sup/line-mini-app-bot/internal/business/summary"
	"time"
)

type Job struct {
	ID, GroupID, Kind, Result, RetryKey, Status string
	Epoch, Revision                             int64
	Cutoff, ExpireAt, LeaseUntil                time.Time
	Lease                                       string
	// Sources contain identifiers only; no additional copy of chat content.
	Sources     []string
	SourceEdits []int64 // Positional versions of Sources; nil for legacy results.
}

func (j Job) Reference() summary.JobReference {
	return summary.JobReference{ID: j.ID, GroupID: j.GroupID, RetryKey: j.RetryKey}
}
