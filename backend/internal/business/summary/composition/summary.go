// Package composition wires Summary's event collection, queue and delivery.
package composition

import (
	"context"
	"net/http"

	"cloud.google.com/go/firestore"
	"github.com/963sup/line-mini-app-bot/internal/business/summary"
	summarydb "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/adapter/firestore"
	summaryhttp "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/adapter/http/summarization"
	summaryline "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/adapter/line"
	summaryapp "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/application/summarization"
	linetransport "github.com/963sup/line-mini-app-bot/internal/transport/line"
)

type Dependencies struct {
	Model interface {
		Summarize(context.Context, string) (string, error)
	}
	Sender interface {
		Send(context.Context, string, string, string) error
	}
	Queue interface {
		Enqueue(context.Context, summary.JobReference) error
	}
}

type Summary struct {
	store   summarydb.Summary
	service summaryapp.Service
	line    summaryline.Summary
}

func New(client *firestore.Client, channel string, d Dependencies) *Summary {
	s := &Summary{store: summarydb.Summary{Client: client, ChannelID: channel}}
	s.service = summaryapp.Service{Store: &s.store, Model: d.Model, Sender: d.Sender}
	s.line = summaryline.Summary{Store: &s.store, Queue: d.Queue}
	return s
}

func (s *Summary) Handler() linetransport.Handler {
	var line *summaryline.Summary
	if s != nil {
		line = &s.line
	}
	return line.Handler()
}

func (s *Summary) Collector() linetransport.Handler {
	var line *summaryline.Summary
	if s != nil {
		line = &s.line
	}
	return linetransport.Handler{Handle: line.Collect, Failure: "summary temporarily unavailable"}
}

func (s *Summary) Worker(verifier interface {
	Verify(context.Context, string) error
}) http.HandlerFunc {
	return summaryhttp.SummaryWorker(&s.service, verifier)
}

func (s *Summary) Run(ctx context.Context, group, id string) error {
	return s.service.Run(ctx, group, id)
}

func (s *Summary) RecoverPending(ctx context.Context, run func(context.Context, string, string) error) error {
	return s.store.RecoverPending(ctx, run)
}

func (s *Summary) Collect(ctx context.Context, group string, message summary.Message) error {
	return s.store.Collect(ctx, group, message)
}

func (s *Summary) CreateOrGetJob(ctx context.Context, group, event, kind string, timestamp int64) (summary.JobReference, error) {
	job, err := s.store.CreateOrGetJob(ctx, group, event, kind, timestamp)
	return job.Reference(), err
}

func (s *Summary) Unsend(ctx context.Context, group, id string) error {
	return s.store.Unsend(ctx, group, id)
}
