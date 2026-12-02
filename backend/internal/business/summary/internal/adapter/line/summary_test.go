package line

import (
	summarycontract "github.com/963sup/line-mini-app-bot/internal/business/summary"
	collectionport "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/application/port/messagecollection"
	summarizationport "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/application/port/summarization"
	summaryentity "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/domain/entity/summarization"
)

import (
	"context"
	"testing"
	"time"

	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
)

type chatStub struct {
	collectionport.Store
	summarizationport.JobCreationStore
	collected           []summarycontract.Message
	group               string
	commands, withdrawn int
	job                 summaryentity.Job
}

func (s *chatStub) Collect(_ context.Context, g string, m summarycontract.Message) error {
	s.group = g
	s.collected = append(s.collected, m)
	return nil
}

func (s *chatStub) CreateOrGetJob(_ context.Context, g, _, _ string, _ int64) (summaryentity.Job, error) {
	s.group = g
	s.commands++
	return s.job, nil
}
func (s *chatStub) Unsend(context.Context, string, string) error { s.withdrawn++; return nil }

type queueStub struct{ calls int }

func (q *queueStub) Enqueue(context.Context, summarycontract.JobReference) error {
	q.calls++
	return nil
}

func TestSummaryCollectsGroupTextSilentlyWithActor(t *testing.T) {
	s := &chatStub{}
	b := &Summary{Store: s}
	e := webhook.MessageEvent{Mode: "active", Timestamp: time.Now().UnixMilli(), Source: webhook.GroupSource{GroupId: "g", UserId: "u"}, Message: webhook.TextMessageContent{Id: "m", Text: "今天討論出貨"}, WebhookEventId: "event"}
	r, handled, err := b.Collect(context.Background(), e)
	if err != nil || handled || r.Message != nil || len(s.collected) != 1 || s.collected[0].UserID != "u" || s.collected[0].ID != "m" || s.group != "g" {
		t.Fatal("must collect silently using event identity")
	}
	e.Source = webhook.UserSource{UserId: "u"}
	_, _, _ = b.Collect(context.Background(), e)
	e.Source = webhook.GroupSource{GroupId: "g", UserId: "u"}
	e.Message = webhook.TextMessageContent{Text: "上班"}
	_, _, _ = b.Collect(context.Background(), e)
	if len(s.collected) != 1 {
		t.Fatal("direct messages and attendance commands must not be collected")
	}
}

func TestSummaryEnqueuesWithoutCallingModel(t *testing.T) {
	s := &chatStub{job: summaryentity.Job{Kind: "summary", Status: "pending"}}
	q := &queueStub{}
	b := &Summary{Store: s, Queue: q}
	e := webhook.MessageEvent{Mode: "active", Timestamp: time.Now().UnixMilli(), ReplyToken: "reply", WebhookEventId: "event", Source: webhook.GroupSource{GroupId: "g", UserId: "u"}, Message: webhook.TextMessageContent{Text: "摘要"}, DeliveryContext: &webhook.DeliveryContext{IsRedelivery: true}}
	r, handled, err := b.Handler().Handle(context.Background(), e)
	if err != nil || !handled || r.Message == nil || q.calls != 1 || s.commands != 1 {
		t.Fatal("must persist and enqueue a command, including redelivery")
	}
	for _, job := range []summaryentity.Job{
		{Kind: "summary", Status: "disabled"}, {Kind: "summary", Status: "done"}, {Kind: "summary", Status: "expired"}, {Kind: "summary", Status: "unknown"}, {Kind: "purge", Status: "pending"},
	} {
		s.job = job
		reply, handled, err := b.Handler().Handle(context.Background(), e)
		if err != nil || !handled || reply.Message != nil || q.calls != 1 {
			t.Fatalf("unexpected dispatch for %+v", job)
		}
	}
}

func TestLegacySummarySwitchCommandsDoNothing(t *testing.T) {
	s := &chatStub{}
	b := &Summary{Store: s}
	for _, command := range []string{"關閉摘要", "開啟摘要"} {
		e := webhook.MessageEvent{Mode: "active", Timestamp: time.Now().UnixMilli(), ReplyToken: "reply", WebhookEventId: "event", Source: webhook.GroupSource{GroupId: "g", UserId: "u"}, Message: webhook.TextMessageContent{Id: "m", Text: command}}
		reply, handled, err := b.Handler().Handle(context.Background(), e)
		collectedReply, collectedHandled, collectionErr := b.Collect(context.Background(), e)
		if err != nil || handled || reply.Message != nil || collectionErr != nil ||
			collectedHandled || collectedReply.Message != nil || s.commands != 0 || len(s.collected) != 0 {
			t.Fatalf("legacy command %q must be inert", command)
		}
	}
}
