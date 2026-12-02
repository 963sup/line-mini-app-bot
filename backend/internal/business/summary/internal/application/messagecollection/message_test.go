package messagecollection

import (
	summarycontract "github.com/963sup/line-mini-app-bot/internal/business/summary"
	"testing"
	"time"

	"github.com/963sup/line-mini-app-bot/internal/business/summary/internal/domain/entity/messagecollection"
)

func TestCollectionWindow(t *testing.T) {
	now := time.Unix(1700000000, 0)
	for _, tc := range []struct {
		offset time.Duration
		want   bool
	}{
		{-24*time.Hour - time.Nanosecond, false},
		{-24 * time.Hour, true},
		{time.Minute, true},
		{time.Minute + time.Nanosecond, false},
	} {
		m := summarycontract.Message{ID: "m", UserID: "u", OccurredAt: now.Add(tc.offset)}
		if messagecollection.CanCollect(m, now) != tc.want {
			t.Errorf("offset %v: want %t", tc.offset, tc.want)
		}
	}
}

func TestEditPreservesOriginalExpiryAndRejectsReplay(t *testing.T) {
	at := time.Unix(1700000000, 0)
	m := summarycontract.Message{OccurredAt: at}
	messagecollection.Retain(&m, 3)
	if !messagecollection.ApplyEdit(&m, "first", at.UnixMilli(), 3, at) {
		t.Fatal("edit at original timestamp rejected")
	}
	if messagecollection.ApplyEdit(&m, "replay", at.UnixMilli(), 3, at) ||
		messagecollection.ApplyEdit(&m, "old epoch", at.UnixMilli()+1, 2, at) ||
		messagecollection.ApplyEdit(&m, "expired", at.UnixMilli()+1, 3, at.Add(24*time.Hour)) {
		t.Fatal("invalid edit accepted")
	}
	if m.Text != "first" || !m.ExpireAt.Equal(at.Add(24*time.Hour)) {
		t.Fatal("rejected edit changed retained message")
	}
}
