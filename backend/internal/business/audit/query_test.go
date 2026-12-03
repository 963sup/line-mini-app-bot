package audit

import (
	"testing"
	"time"
)

func TestOwnerPageExpiryAndStableTies(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	events := []Event{{ID: "a", At: now, Action: "grant"}, {ID: "c", At: now, Action: "grant"}, {ID: "c", At: now, Action: "grant"}, {ID: "b", At: now, Action: "remove"}, {ID: "old", At: now.Add(-OnlineWindow), Action: "grant"}}
	f := Filter{Limit: 1, Action: "grant"}
	first, err := ProjectPage(now, f, nil, events)
	if err != nil || len(first.Events) != 1 || first.Events[0].ID != "c" || first.Next == nil {
		t.Fatal(first, err)
	}
	second, err := ProjectPage(now, f, first.Next, events)
	if err != nil || len(second.Events) != 1 || second.Events[0].ID != "a" || second.Next != nil {
		t.Fatal(second, err)
	}
	expired, err := ProjectPage(now.Add(OnlineWindow), f, first.Next, events)
	if err != nil || len(expired.Events) != 0 {
		t.Fatal(expired, err)
	}
}
