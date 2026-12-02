package line

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	teamdto "github.com/963sup/line-mini-app-bot/internal/business/team/internal/application/dto"
	teamentity "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/entity"
	teamevent "github.com/963sup/line-mini-app-bot/internal/business/team/internal/domain/event"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type observerStore struct {
	name               string
	lookupErr, saveErr error
	lookups            int
	saved              []teamevent.Observation
}

func (s *observerStore) Observe(_ context.Context, o teamevent.Observation) error {
	s.saved = append(s.saved, o)
	return s.saveErr
}

func (s *observerStore) GetByID(context.Context, string) (teamentity.Group, error) {
	s.lookups++
	return teamentity.Group{Name: s.name}, s.lookupErr
}

func (*observerStore) Candidates(context.Context, string, string) (teamdto.Page, error) {
	return teamdto.Page{}, nil
}

func TestObserverPreservesDomainNameLifecycleAndFailures(t *testing.T) {
	gid := "C" + strings.Repeat("a", 32)
	source := webhook.GroupSource{GroupId: gid, UserId: "actor"}
	message := webhook.MessageEvent{Source: source, Timestamp: 1700000000123, Mode: "active", WebhookEventId: "message"}
	join := webhook.JoinEvent{Source: source, Timestamp: message.Timestamp, Mode: "active", WebhookEventId: "join"}
	leave := webhook.LeaveEvent{Source: source, Timestamp: message.Timestamp, Mode: "active", WebhookEventId: "leave"}
	failure := errors.New("domain storage failure")
	for _, tc := range []struct {
		name                  string
		event                 webhook.EventInterface
		current               string
		lookupErr, saveErr    error
		lookups, names, saves int
		state                 string
		failed                bool
	}{
		{"join refreshes name", join, "stored", nil, nil, 0, 1, 1, "ACTIVE", false},
		{"message retains name", message, "stored", nil, nil, 1, 0, 1, "ACTIVE", false},
		{"new group looks up name", message, "", teamentity.ErrNotFound, nil, 1, 1, 1, "ACTIVE", false},
		{"leave never looks up name", leave, "stored", nil, nil, 0, 0, 1, "INACTIVE", false},
		{"lookup failure propagates", message, "", failure, nil, 1, 0, 0, "", true},
		{"save failure propagates", message, "stored", nil, failure, 1, 0, 1, "ACTIVE", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &observerStore{name: tc.current, lookupErr: tc.lookupErr, saveErr: tc.saveErr}
			names := 0
			o := Observer{Store: store, GroupName: func(_ context.Context, id string) string {
				names++
				if id != gid {
					t.Fatal("wrong group")
				}
				return "current name"
			}}
			group, ok := linetransport.DecodeGroupEvent(tc.event)
			if !ok {
				t.Fatal("invalid test group event")
			}
			err := o.Observe(context.Background(), tc.event, &group)
			if errors.Is(err, failure) != tc.failed || store.lookups != tc.lookups || names != tc.names || len(store.saved) != tc.saves {
				t.Fatalf("err=%v lookups=%d names=%d saves=%d", err, store.lookups, names, len(store.saved))
			}
			if tc.saves > 0 {
				got := store.saved[0]
				if got.GroupID != gid || got.Status != tc.state || !got.At.Equal(time.UnixMilli(message.Timestamp)) || len(got.Users) != 1 || got.Users[0] != "actor" {
					t.Fatalf("domain observation changed: %+v", got)
				}
				if (got.Name == "current name") != (tc.names > 0) {
					t.Fatalf("name lookup changed: %+v", got)
				}
			}
		})
	}
}
