package firestore

import (
	"github.com/963sup/line-mini-app-bot/internal/business/summary/domain/entity/messagecollection"
	summaryentity "github.com/963sup/line-mini-app-bot/internal/business/summary/domain/entity/summarization"
)

import (
	"context"
)

func (s *Summary) Edit(ctx context.Context, g, id, text string, timestamp int64) error {
	return translateError(s.editOperation(ctx, g, id, text, timestamp), nil)
}

func (s *Summary) Collect(ctx context.Context, g string, m messagecollection.Message) error {
	return translateError(s.collectOperation(ctx, g, m), nil)
}

func (s *Summary) Unsend(ctx context.Context, g, id string) error {
	return translateError(s.unsendOperation(ctx, g, id), nil)
}

func (s *Summary) CreateOrGetJob(ctx context.Context, g, event, command string, timestamp int64) (summaryentity.Job, error) {
	value0, err := s.createOrGetJobOperation(ctx, g, event, command, timestamp)
	return value0, translateError(err, nil)
}

func (s *Summary) Claim(ctx context.Context, g, id string) (summaryentity.Job, bool, error) {
	value0, value1, err := s.claimOperation(ctx, g, id)
	return value0, value1, translateError(err, nil)
}

func (s *Summary) Messages(ctx context.Context, j summaryentity.Job) ([]messagecollection.Message, error) {
	value0, err := s.messagesOperation(ctx, j)
	return value0, translateError(err, nil)
}

func (s *Summary) SaveResult(ctx context.Context, j summaryentity.Job) error {
	return translateError(s.saveResultOperation(ctx, j), nil)
}

func (s *Summary) MarkDone(ctx context.Context, j summaryentity.Job) error {
	return translateError(s.markDoneOperation(ctx, j), nil)
}

func (s *Summary) CanPublish(ctx context.Context, j summaryentity.Job) (bool, error) {
	value0, err := s.canPublishOperation(ctx, j)
	return value0, translateError(err, nil)
}

func (s *Summary) PurgePriorEpochs(ctx context.Context, j summaryentity.Job) error {
	return translateError(s.purgePriorEpochsOperation(ctx, j), nil)
}
