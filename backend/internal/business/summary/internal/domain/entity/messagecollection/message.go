package messagecollection

import (
	"github.com/963sup/line-mini-app-bot/internal/business/summary"
	"time"
)

const retention = 24 * time.Hour

func CanCollect(m summary.Message, now time.Time) bool {
	return m.ID != "" && m.UserID != "" && !m.OccurredAt.Before(now.Add(-retention)) && !m.OccurredAt.After(now.Add(time.Minute))
}

// Retain assigns the collection epoch and keeps expiry relative to the original event.
func Retain(m *summary.Message, epoch int64) {
	m.Epoch = epoch
	m.ExpireAt = m.OccurredAt.Add(retention)
}

// ApplyEdit returns true when the retained message accepts this edit.
func ApplyEdit(m *summary.Message, text string, timestamp, epoch int64, now time.Time) bool {
	if m.Deleted || m.Epoch != epoch || !m.ExpireAt.After(now) || timestamp <= m.EditedAt || timestamp < m.OccurredAt.UnixMilli() {
		return false
	}
	m.Text, m.EditedAt = text, timestamp
	return true
}
