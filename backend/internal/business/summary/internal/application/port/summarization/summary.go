package summarization

import (
	"context"
	summarycontract "github.com/963sup/line-mini-app-bot/internal/business/summary"
	summaryentity "github.com/963sup/line-mini-app-bot/internal/business/summary/internal/domain/entity/summarization"
)

type JobCreationStore interface {
	CreateOrGetJob(context.Context, string, string, string, int64) (summaryentity.Job, error)
}

type Store interface {
	Claim(context.Context, string, string) (summaryentity.Job, bool, error)
	Messages(context.Context, summaryentity.Job) ([]summarycontract.Message, error)
	SaveResult(context.Context, summaryentity.Job) error
	CanPublish(context.Context, summaryentity.Job) (bool, error)
	MarkDone(context.Context, summaryentity.Job) error
	PurgePriorEpochs(context.Context, summaryentity.Job) error
}

type Model interface {
	Summarize(context.Context, string) (string, error)
}

type Queue interface {
	Enqueue(context.Context, summarycontract.JobReference) error
}

type Sender interface {
	Send(context.Context, string, string, string) error
}
